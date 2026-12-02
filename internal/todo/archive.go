package todo

// Archive moves every done task, in list order, from the tasks to the end of
// the archive and returns them (an empty slice when there are none). Open
// tasks keep their order. IDs are not reused: the counter is not changed.
// Operations that take an ID do not see archived tasks.
func (l *List) Archive() []Task {
	moved := []Task{}
	kept := l.tasks[:0:0]
	for _, t := range l.tasks {
		if t.Done {
			moved = append(moved, t)
		} else {
			kept = append(kept, t)
		}
	}
	if len(moved) == 0 {
		return moved
	}
	l.tasks = kept
	l.archived = append(l.archived, moved...)
	out := make([]Task, len(moved))
	for i, t := range moved {
		out[i] = t.clone()
	}
	return out
}

// Archived returns a copy of the archive in order (nil when it is empty).
func (l *List) Archived() []Task {
	var out []Task
	if len(l.archived) > 0 {
		out = make([]Task, len(l.archived))
	}
	for i, t := range l.archived {
		out[i] = t.clone()
	}
	return out
}
