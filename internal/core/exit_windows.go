package core

// RecordedChildExited distinguishes a dead managed child from a missing
// record (normal stop) or a process that cannot be queried.
func RecordedChildExited(path string) bool {
	rec, err := ReadPID(path)
	if err != nil || rec.Created == 0 {
		return false
	}
	live, err := matchesLive(rec)
	return err == nil && !live
}
