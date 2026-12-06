package main

import "sort"

type sessionFlags struct {
	Pinned   bool `json:"pinned,omitempty"`
	Archived bool `json:"archived,omitempty"`
}

func (a *app) sessionLess(left, right *session) bool {
	lp, rp := a.sessionFlags[left.ID].Pinned, a.sessionFlags[right.ID].Pinned
	if lp != rp {
		return lp
	}
	if a.host != nil {
		return left.Modified > right.Modified
	}
	return groupOrder(left) < groupOrder(right)
}

func (a *app) saveSessionFlags(s *session, flags sessionFlags) bool {
	if a.sessionFlags == nil {
		a.sessionFlags = make(map[string]sessionFlags)
	}
	old, existed := a.sessionFlags[s.ID]
	if flags == (sessionFlags{}) {
		delete(a.sessionFlags, s.ID)
	} else {
		a.sessionFlags[s.ID] = flags
	}
	if a.host != nil {
		if err := a.host.savePreferences(a); err != nil {
			if existed {
				a.sessionFlags[s.ID] = old
			} else {
				delete(a.sessionFlags, s.ID)
			}
			a.pendingToast = "Chat preferences: " + err.Error()
			return false
		}
	}
	return true
}

func (a *app) pinSession(s *session, pinned bool) {
	if s == nil {
		return
	}
	flags := a.sessionFlags[s.ID]
	flags.Pinned = pinned
	if a.saveSessionFlags(s, flags) {
		a.pendingToast = chooser(pinned, "Pinned chat", "Unpinned chat")
	}
}

func (a *app) archiveSession(s *session, archived bool) {
	if s == nil {
		return
	}
	if archived && (s.Status == "running" || s.Status == "awaiting" || (a.host != nil && len(a.host.queuedPrompts(s)) > 0)) {
		a.pendingToast = "Stop the turn and resolve queued messages before archiving"
		return
	}
	flags := a.sessionFlags[s.ID]
	flags.Archived = archived
	if !a.saveSessionFlags(s, flags) {
		return
	}
	a.pendingToast = chooser(archived, "Archived chat", "Restored chat")
	if archived && a.activeID == s.ID {
		for _, candidate := range a.sessions {
			if candidate.ID != s.ID && !a.sessionFlags[candidate.ID].Archived {
				a.selectSession(candidate.ID)
				return
			}
		}
		a.newSessionFor(a.projectByKey(s.Project))
	}
}

func (a *app) archivedCount() int {
	count := 0
	for _, s := range a.sessions {
		if a.sessionFlags[s.ID].Archived {
			count++
		}
	}
	return count
}

func (a *app) chatFlagsLabel(s *session) string {
	flags := a.sessionFlags[s.ID]
	if flags.Archived {
		return "Archived"
	}
	if flags.Pinned {
		return "Pinned"
	}
	return ""
}

func (a *app) openArchivedChats() {
	a.search, a.filter = "", 3
	a.openPage("search")
}

func (a *app) sidebarSessions() []*session {
	var chats []*session
	for _, s := range a.sessions {
		if !a.sessionFlags[s.ID].Archived {
			chats = append(chats, s)
		}
	}
	sort.SliceStable(chats, func(i, j int) bool { return a.sessionLess(chats[i], chats[j]) })
	return chats
}

func (a *app) projectChats(project string) []*session {
	var chats []*session
	for _, s := range a.sessions {
		if s.Project == project && !a.sessionFlags[s.ID].Archived {
			chats = append(chats, s)
		}
	}
	sort.SliceStable(chats, func(i, j int) bool { return a.sessionLess(chats[i], chats[j]) })
	return chats
}
