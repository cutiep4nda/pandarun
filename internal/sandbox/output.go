package sandbox

// limitedBuffer keeps the first max bytes and discards the rest. It keeps
// accepting writes so that a noisy program is not blocked or killed early.
type limitedBuffer struct {
	max       int
	data      []byte
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	keep := min(len(p), b.max-len(b.data))
	b.data = append(b.data, p[:keep]...)
	if keep < len(p) {
		b.truncated = true
	}
	return len(p), nil
}
