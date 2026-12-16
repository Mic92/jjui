package comment

// lineKey names a changed line by its hunk and its place in it.
type lineKey struct {
	hunk   string
	offset int
}

// checkStore holds the changed lines picked for the next restore, squash or
// split, per file.
type checkStore struct {
	files   map[string]map[lineKey]bool
	version uint64
}

func (s *checkStore) has(file string, key lineKey) bool {
	return s.files[file][key]
}

func (s *checkStore) set(file string, key lineKey, checked bool) {
	if s.has(file, key) == checked {
		return
	}
	s.version++
	if !checked {
		delete(s.files[file], key)
		if len(s.files[file]) == 0 {
			delete(s.files, file)
		}
		return
	}
	if s.files == nil {
		s.files = make(map[string]map[lineKey]bool)
	}
	if s.files[file] == nil {
		s.files[file] = make(map[lineKey]bool)
	}
	s.files[file][key] = true
}

func (s *checkStore) empty() bool {
	return len(s.files) == 0
}

func (s *checkStore) clear() {
	if s.empty() {
		return
	}
	s.files = nil
	s.version++
}

// hunks counts the hunks of file with at least one checked line.
func (s *checkStore) hunks(file string) int {
	seen := make(map[string]bool)
	for key := range s.files[file] {
		seen[key.hunk] = true
	}
	return len(seen)
}

// elsewhere counts the checked hunks outside file and the files they are in.
func (s *checkStore) elsewhere(file string) (hunks, files int) {
	for path := range s.files {
		if path != file {
			hunks += s.hunks(path)
			files++
		}
	}
	return hunks, files
}

// prune drops the checks whose line is no longer in files and returns how
// many hunks lost checks.
func (s *checkStore) prune(files []fileItem) int {
	valid := make(map[string]map[lineKey]bool)
	for _, file := range files {
		if file.Patch == nil {
			continue
		}
		keys := make(map[lineKey]bool)
		for index := range file.Patch.Lines {
			if key, ok := file.Patch.lineKey(index); ok {
				keys[key] = true
			}
		}
		valid[file.Path] = keys
	}
	dropped := make(map[[2]string]bool)
	for path, keys := range s.files {
		for key := range keys {
			if !valid[path][key] {
				dropped[[2]string{path, key.hunk}] = true
				s.set(path, key, false)
			}
		}
	}
	return len(dropped)
}

// lineKey is the key of the changed line at index.
func (f patchFile) lineKey(index int) (lineKey, bool) {
	if index < 0 || index >= len(f.Lines) {
		return lineKey{}, false
	}
	if kind := f.Lines[index].Kind; kind != lineAdded && kind != lineRemoved {
		return lineKey{}, false
	}
	hunk := f.hunkAt(index)
	if hunk < 0 {
		return lineKey{}, false
	}
	return lineKey{hunk: f.Hunks[hunk].Key, offset: index - f.Hunks[hunk].Header}, true
}

// checkedIn counts the changed lines in the range [start, end) of file and
// how many of them are checked.
func (s *checkStore) checkedIn(file *fileItem, start, end int) (checked, total int) {
	if file == nil || file.Patch == nil {
		return 0, 0
	}
	for index := max(start, 0); index < min(end, len(file.Patch.Lines)); index++ {
		key, ok := file.Patch.lineKey(index)
		if !ok {
			continue
		}
		total++
		if s.has(file.Path, key) {
			checked++
		}
	}
	return checked, total
}

// toggle checks the changed lines in [start, end), or unchecks them when all
// of them are checked already.
func (s *checkStore) toggle(file *fileItem, start, end int) {
	checked, total := s.checkedIn(file, start, end)
	if total == 0 {
		return
	}
	for index := max(start, 0); index < min(end, len(file.Patch.Lines)); index++ {
		if key, ok := file.Patch.lineKey(index); ok {
			s.set(file.Path, key, checked != total)
		}
	}
}

// invert flips every changed line of file.
func (s *checkStore) invert(file *fileItem) {
	if file == nil || file.Patch == nil {
		return
	}
	for index := range file.Patch.Lines {
		if key, ok := file.Patch.lineKey(index); ok {
			s.set(file.Path, key, !s.has(file.Path, key))
		}
	}
}
