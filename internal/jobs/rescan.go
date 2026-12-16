package jobs

import (
	"context"
	"slices"
	"strconv"
)

type placedFolder struct {
	ref albumRef
	lib string
	rel string
}

func (m *Manager) enqueue(ref albumRef) {
	m.queue.Lock()
	m.active++
	m.queue.Unlock()
	m.albums <- ref
}

func (m *Manager) placed(ref albumRef, lib, rel string) {
	m.queue.Lock()
	m.toScan = append(m.toScan, placedFolder{ref: ref, lib: lib, rel: rel})
	m.queue.Unlock()
}

func (m *Manager) albumFinished() {
	m.queue.Lock()
	m.active--
	var batch []placedFolder
	if m.active == 0 {
		batch, m.toScan = m.toScan, nil
	}
	m.queue.Unlock()
	if len(batch) > 0 && m.rescan != nil {
		go m.rescanFolders(batch)
	}
}

func (m *Manager) rescanFolders(batch []placedFolder) {
	var libs []string
	byLib := map[string][]placedFolder{}
	for _, p := range batch {
		if _, ok := byLib[p.lib]; !ok {
			libs = append(libs, p.lib)
		}
		byLib[p.lib] = append(byLib[p.lib], p)
	}
	for _, lib := range libs {
		var rels []string
		for _, p := range byLib[lib] {
			if !slices.Contains(rels, p.rel) {
				rels = append(rels, p.rel)
			}
		}
		msg, failed := m.askForRescan(m.root, lib, rels)
		if msg == "" {
			continue
		}
		for _, p := range byLib[lib] {
			m.update(m.root, p.ref.job, func(j *Job) error {
				if p.ref.index < len(j.Albums) && j.Albums[p.ref.index].Placed == p.rel {
					j.Albums[p.ref.index].Rescan, j.Albums[p.ref.index].RescanErr = msg, failed
				}
				return nil
			})
		}
	}
}

func (m *Manager) askForRescan(ctx context.Context, lib string, rels []string) (string, bool) {
	name, err := m.rescan(ctx, lib, rels)
	switch {
	case name == "":
		return "", false
	case err != nil:
		m.log.Warn("the media server didn't start a scan", "server", name, "folders", len(rels), "err", err)
		return name + " didn't start a scan (" + err.Error() + "). The album shows up after its next scan.", true
	}
	if len(rels) == 1 {
		return "Asked " + name + " to scan the new folder.", false
	}
	return "Asked " + name + " to scan the " + strconv.Itoa(len(rels)) + " new folders.", false
}
