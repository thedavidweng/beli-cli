package safety

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"sync"
)

const (
	tailChunkSize        = 1 << 16
	tailInitialChunkSize = 1 << 13
)

var auditTailBufPool = sync.Pool{
	New: func() any {
		return new([tailChunkSize]byte)
	},
}

func pooledAuditTailBuffer() *[tailChunkSize]byte {
	if buf, ok := auditTailBufPool.Get().(*[tailChunkSize]byte); ok {
		return buf
	}
	return new([tailChunkSize]byte)
}

func initialAuditTailChunk(limit int) int {
	size := tailInitialChunkSize
	for capacity := 50; size < tailChunkSize && limit > capacity; capacity <<= 1 {
		size <<= 1
	}
	return size
}

// readAuditTail reads the last `limit` valid (parseable) audit entries from
// an already-open file by scanning backwards in chunks, so the cost is
// proportional to the tail of the file rather than its full size. Malformed
// lines are skipped. Entries are returned oldest-to-newest, matching the exact
// ordering and content of a full forward scan.
func readAuditTail(f *os.File, limit int) ([]AuditEntry, error) {
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, err
	}
	capHint := limit
	if capHint > 1024 {
		capHint = 1024
	}
	entries := make([]AuditEntry, 0, capHint)
	buf := pooledAuditTailBuffer()
	defer auditTailBufPool.Put(buf)
	var pending []byte
	pos := size
	chunkSize := initialAuditTailChunk(limit)
	for pos > 0 && len(entries) < limit {
		n := int64(chunkSize)
		if pos < n {
			n = pos
		}
		pos -= n
		chunk := (*buf)[:int(n)]
		if _, err := f.ReadAt(chunk, pos); err != nil {
			return nil, err
		}
		end := len(chunk)
		for end > 0 && len(entries) < limit {
			nl := bytes.LastIndexByte(chunk[:end], '\n')
			var segment []byte
			if nl < 0 {
				segment = chunk[:end]
			} else {
				segment = chunk[nl+1 : end]
			}
			if nl < 0 {
				combined := make([]byte, 0, len(segment)+len(pending))
				combined = append(combined, segment...)
				combined = append(combined, pending...)
				pending = combined
				break
			}
			entries = appendAuditLine(entries, segment, pending)
			pending = nil
			end = nl
		}
		if chunkSize < tailChunkSize {
			chunkSize <<= 1
		}
	}
	if len(entries) < limit && len(pending) > 0 {
		entries = appendAuditLine(entries, pending[:len(pending):len(pending)], nil)
	}
	if len(entries) == 0 {
		return nil, nil
	}
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}
	return entries, nil
}

func appendAuditLine(entries []AuditEntry, segment, pending []byte) []AuditEntry {
	line := segment
	if len(pending) > 0 {
		full := make([]byte, 0, len(segment)+len(pending))
		full = append(full, segment...)
		full = append(full, pending...)
		line = full
	}
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return entries
	}
	var e AuditEntry
	if err := json.Unmarshal(line, &e); err != nil {
		return entries
	}
	return append(entries, e)
}
