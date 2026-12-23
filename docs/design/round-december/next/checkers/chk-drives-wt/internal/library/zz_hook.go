package library

// (Only in this scratch copy: lets a test of another package pretend a slow drive.)
func SetTouch(f func(string) error) { touch = f }
