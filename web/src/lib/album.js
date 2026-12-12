export const shownOf = (album) => album.shown || album.preview

export const canAdd = (album) => !album.state || album.state === 'failed' || album.state === 'waiting_library'

export const totalDuration = (p) => p.tracks.reduce((n, t) => n + t.duration, 0)

export const trackNumber = (p, t) => `${p.discs > 1 ? `${t.disc}-` : ''}${t.number}`

export const byline = (p) => `${p.artist || 'Unknown artist'}${p.year ? ` · ${p.year}` : ''}`
