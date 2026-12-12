package library

import (
	"fmt"
	"os/user"
	"strconv"
)

type ids struct {
	uid, gid int
}

type owner struct {
	known bool
	uid   int
	gid   int
	self  ids
}

func (o owner) label() string {
	name := strconv.Itoa(o.uid)
	if u, err := user.LookupId(name); err == nil && u.Username != "" {
		return fmt.Sprintf("%s (%d:%d)", u.Username, o.uid, o.gid)
	}
	return fmt.Sprintf("user %d:%d", o.uid, o.gid)
}
