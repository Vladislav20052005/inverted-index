package trees

import (
	"encoding/binary"
	"fmt"
	"io"
	"iter"
	"log"
	"os"
	"sync"
)

// [datablock]keyRangeblock
// datablock = [len(key)|len(value)|key|value] (< maxBlockSize)
// keyRangeblock = [len(key)|key|offset]

type rwfile struct {
	file     *os.File
	fileName string

	maxBlockSize int64
	wbuffer      []byte

	mu sync.Mutex
}

func (f *rwfile) Write(key string, value []byte) (bytesWritten int64, endOfBlock bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	bytesWritten = int64(16 + (len([]byte(key)) + len([]byte(value))))
	endOfBlock = false

	if bytesWritten > f.maxBlockSize {
		log.Fatal("To big key value to write")
		bytesWritten = 0
		return
	}
	if int64(len(f.wbuffer))+bytesWritten > f.maxBlockSize {
		f.file.Write(f.wbuffer)
		f.wbuffer = nil
		f.wbuffer = make([]byte, 0)
		endOfBlock = true
	}

	lenBuffer := make([]byte, 16)
	binary.LittleEndian.PutUint64(lenBuffer[0:8], uint64(len([]byte(key))))
	binary.LittleEndian.PutUint64(lenBuffer[8:16], uint64(len([]byte(value))))
	f.wbuffer = append(f.wbuffer, lenBuffer...)
	f.wbuffer = append(f.wbuffer, []byte(key)...)
	f.wbuffer = append(f.wbuffer, []byte(value)...)
	return
}

func (f *rwfile) Flush() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.file.Write(f.wbuffer)
	f.wbuffer = nil
	f.wbuffer = make([]byte, 0)
}

func (f *rwfile) Read(from, to int64) iter.Seq2[string, []byte] {
	return func(yield func(string, []byte) bool) {
		f.mu.Lock()
		defer f.mu.Unlock()
		_, err := f.file.Seek(from, io.SeekStart)
		if err != nil {
			log.Fatal("While seek ", err)
		}
		buffer := make([]byte, to-from)
		_, err = f.file.Read(buffer)
		if err != nil {
			log.Fatal("While read ", err, from, to)
		}
		var ptr uint64 = 0
		for ptr < uint64(len(buffer)) {
			keyLen := binary.LittleEndian.Uint64(buffer[ptr : ptr+8])
			valueLen := binary.LittleEndian.Uint64(buffer[ptr+8 : ptr+16])
			ptr += 16
			key := string(buffer[ptr : ptr+keyLen])
			ptr += keyLen
			value := buffer[ptr : ptr+valueLen]
			ptr += valueLen

			if !yield(key, value) {
				buffer = nil
				return
			}
		}
		buffer = nil
	}
}

func (f *rwfile) DeleteFile() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.file.Close()
	err := os.Remove(fmt.Sprintf("trees/disk-components/%s", f.fileName))
	if err != nil {
		log.Fatal("Error closing file:", err)
	}
}

type SSTable struct {
	size      int
	keyRanges []string
	offsets   []int64

	f  *rwfile
	bf *BlumFilter
}

func CreateSSTable(c []component, fileName string, maxBlockSize int64, bf *BlumFilter, onCollision func(v1, v2 []byte) []byte) *SSTable {
	file, err := os.Create(fmt.Sprintf("trees/disk-components/%s", fileName))
	if err != nil {
		log.Fatal("Error creating file:", err)
	}

	f := rwfile{file, fileName, maxBlockSize, []byte{}, sync.Mutex{}}

	keyRanges := []string{}
	offsets := []int64{}
	offsets = append(offsets, 0)

	var writtenByteAll int64 = 0
	var size int = 0
	write := func(k string, v []byte) {
		bf.Add([]byte(k))
		bytesWritten, endOfBlock := f.Write(k, v)
		if endOfBlock {
			keyRanges = append(keyRanges, k)
			offsets = append(offsets, int64(writtenByteAll))
		}
		writtenByteAll += bytesWritten
		size++
	}

	/*

		next1, stop1 := iter.Pull2(c1.All())
		defer stop1()
		next2, stop2 := iter.Pull2(c2.All())
		defer stop2()
		k1, v1, ok1 := next1()
		k2, v2, ok2 := next2()

		for {
			if !ok1 && !ok2 {
				break
			}
			if ok1 && ok2 && k1 == k2 {
				write(k1, v1)
				k1, v1, ok1 = next1()
				k2, v2, ok2 = next2()
			} else if ok1 && (!ok2 || k1 < k2) {
				write(k1, v1)
				k1, v1, ok1 = next1()
			} else if ok2 && (!ok1 || k2 < k1) {
				write(k2, v2)
				k2, v2, ok2 = next2()
			}

		}
	*/
	///////////////////////////

	next := make([]func() (string, []byte, bool), len(c))
	stop := make([]func(), len(c))
	for i := range c {
		next[i], stop[i] = iter.Pull2(c[i].All())
		defer stop[i]()
	}

	k := make([]string, len(c))
	v := make([][]byte, len(c))
	ok := make([]bool, len(c))

	for i := range c {
		k[i], v[i], ok[i] = next[i]()
	}

	for {
		overallOk := false
		for i := range c {
			overallOk = overallOk || ok[i]
		}
		if !overallOk {
			break
		}

		firstOk := true
		minKey := ""
		for i := range c {
			if ok[i] {
				if k[i] < minKey || firstOk {
					minKey = k[i]
				}
				firstOk = false
			}
		}
		firstOccurrence := true

		var keyToWrite string = ""
		var valueToWrite []byte = nil
		for i := range c {
			if ok[i] && k[i] == minKey {
				if firstOccurrence {
					// write(k[i], v[i])
					keyToWrite = k[i]
					valueToWrite = v[i]
					firstOccurrence = false
				}
				valueToWrite = onCollision(valueToWrite, v[i])
				k[i], v[i], ok[i] = next[i]()
			}
		}
		write(keyToWrite, valueToWrite)

	}

	//////////////////////////
	f.Flush()
	offsets = append(offsets, int64(writtenByteAll))

	// write key range on disk

	return &SSTable{size, keyRanges, offsets, &f, bf}
}

func (table *SSTable) ClearData() {
	table.f.DeleteFile()
}

func (table *SSTable) Find(key string) []byte {
	if !table.bf.Check([]byte(key)) {
		return nil
	}
	var foundIndex int64 = int64(len(table.keyRanges))
	for i, currKey := range table.keyRanges {
		if key < currKey {
			foundIndex = int64(i)
			break
		}
	}

	for k, v := range table.f.Read(table.offsets[foundIndex], table.offsets[foundIndex+1]) {
		if key == k {
			return v
		}
	}
	return nil
}

func (table *SSTable) FindRange(key1, key2 string) (keys []string, values [][]byte) {
	var foundIndex1 int64 = int64(len(table.keyRanges))
	for i, currKey := range table.keyRanges {
		if key1 < currKey {
			foundIndex1 = int64(i)
			break
		}
	}

	keys = []string{}
	values = [][]byte{}
	for i := foundIndex1; i < int64(len(table.offsets)-1); i++ {
		for k, v := range table.f.Read(table.offsets[i], table.offsets[i+1]) {
			if key2 <= k {
				return
			}
			if key1 <= k {
				keys = append(keys, k)
				values = append(values, v)
			}
		}
	}
	return
}

func (table *SSTable) All() iter.Seq2[string, []byte] {
	return func(yield func(string, []byte) bool) {
		for i := 0; i < len(table.offsets)-1; i++ {
			if table.offsets[i+1]-table.offsets[i] > table.f.maxBlockSize {
				log.Fatal("r ", table.offsets)
				return
			}
			for k, v := range table.f.Read(table.offsets[i], table.offsets[i+1]) {
				if !yield(k, v) {
					return
				}
			}
		}
	}
}

func (table *SSTable) Size() int {
	return table.size
}
