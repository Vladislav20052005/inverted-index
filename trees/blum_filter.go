package trees

import (
	"encoding/binary"
	"hash/fnv"
	"sync"
)

type BlumFilter struct {
	array            []byte
	hashFunctionsNum int

	mu sync.Mutex
}

func CreateBlumFilter(arraySize, hashFunctionsNum int) *BlumFilter {
	return &BlumFilter{make([]byte, arraySize), hashFunctionsNum, sync.Mutex{}}
}

func (bf *BlumFilter) hash(key []byte, i uint32) uint32 {

	h := fnv.New32a()
	h.Write([]byte(key))
	buffer := [4]byte{}
	binary.LittleEndian.PutUint32(buffer[:], i)
	h.Write(buffer[:])
	return h.Sum32()
}

func (bf *BlumFilter) Add(key []byte) {
	bf.mu.Lock()
	defer bf.mu.Unlock()
	for i := 0; i < bf.hashFunctionsNum; i++ {
		bf.array[bf.hash(key, uint32(i))%uint32(len(bf.array))] = 1
	}
}

func (bf *BlumFilter) Check(key []byte) bool {
	bf.mu.Lock()
	defer bf.mu.Unlock()
	for i := 0; i < bf.hashFunctionsNum; i++ {
		if bf.array[bf.hash(key, uint32(i))%uint32(len(bf.array))] == 0 {
			return false
		}
	}
	return true
}
