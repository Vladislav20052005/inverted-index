package main

import (
	"bytes"
	"encoding/binary"
	"strings"

	"inverted-index/trees"

	"github.com/RoaringBitmap/roaring"
	"github.com/aaaton/golem/v4"
	"github.com/aaaton/golem/v4/dicts/en"
)

func uint32ToBytes(x uint32) []byte {
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint32(buf, x)
	return buf
}

func bytesToUint32(x []byte) uint32 {
	return binary.LittleEndian.Uint32(x)
}

func uint64ToBytes(x uint64) []byte {
	buf := make([]byte, 8)
	binary.LittleEndian.PutUint64(buf, x)
	return buf
}

func bytesToUint64(x []byte) uint64 {
	return binary.LittleEndian.Uint64(x)
}

type KeyValue interface {
	Find(key string) []byte
	FindRange(key1, key2 string) ([]string, [][]byte)
	Insert(key string, value []byte)
}

type InvertedIndex struct {
	IdToDocs KeyValue
	WordToId KeyValue

	lemmatizer *golem.Lemmatizer

	idDocCtr  uint32
	idWordCtr uint64
}

const separators string = ` !@#$%^&*(){}[]_+-=;:,.<>/?|'~"` + "`"

var stopWords map[string]bool = map[string]bool{
	" ":   true,
	"in":  true,
	"on":  true,
	"at":  true,
	"and": true,
	"or":  true,
	"not": true,
	"to":  true,
	"a":   true,
	"the": true,
}

func (ii *InvertedIndex) Process(doc string) []string {

	splitFunc := func(r rune) bool {
		return strings.ContainsRune(separators, r)
	}

	splitted := strings.FieldsFunc(doc, splitFunc)

	ret := make([]string, 0)

	for _, word := range splitted {
		if _, ok := stopWords[word]; !ok {
			ret = append(ret, word)
		}
	}

	for i, word := range ret {
		ret[i] = ii.lemmatizer.Lemma(word)
	}

	return ret

}

func CreateInvertedIndex() *InvertedIndex {
	lemmatizer, err := golem.New(en.New())
	if err != nil {
		panic(err)
	}
	return &InvertedIndex{
		trees.CreateLSMTree(
			10,
			1024*64,
			32,
			500,
			7,
			10,
			64,
			32,
			func(v1, v2 []byte) []byte {
				rb1 := byteArrAsRB(v1[:len(v1)-1])
				rb2 := byteArrAsRB(v2[:len(v2)-1])
				rb1.Or(rb2)
				// fmt.Println("call", rb1)
				// fmt.Println("call", rbAsByteArr(rb1))

				ret := rbAsByteArr(rb1)
				ret = append(ret, 0)
				return ret
			},
		),
		trees.CreateBPlusTree(10, nil),
		lemmatizer,

		0, 0,
	}
}

func (ii *InvertedIndex) AddDocument(doc string) (docId uint32) {
	docId = ii.idDocCtr
	ii.idDocCtr++

	words := ii.Process(doc)

	for _, word := range words {
		var wordId uint64

		wordIdBuf := ii.WordToId.Find(word)
		if wordIdBuf == nil {
			wordId = ii.idWordCtr
			ii.idWordCtr++
			ii.WordToId.Insert(word, uint64ToBytes(wordId))
		} else {
			wordId = bytesToUint64(wordIdBuf)
		}
		// fmt.Println(wordId, docId, rbAsByteArr(roaring.BitmapOf(docId)))
		ii.IdToDocs.Insert(string(uint64ToBytes(wordId)), rbAsByteArr(roaring.BitmapOf(docId)))
	}

	return
}

func rbAsByteArr(rb *roaring.Bitmap) []byte {
	buf := new(bytes.Buffer)
	rb.WriteTo(buf)
	return buf.Bytes()
}

func byteArrAsRB(ba []byte) *roaring.Bitmap {
	cpy := make([]byte, len(ba))
	copy(cpy, ba)
	buf := bytes.NewBuffer(cpy)

	docsIds := roaring.New()
	docsIds.ReadFrom(buf)

	// fmt.Println(docsIds.String())

	return docsIds
}

func (ii *InvertedIndex) wordAsRB(word string) *roaring.Bitmap {
	id := ii.WordToId.Find(word)
	// fmt.Println(word, id)
	byteArr := ii.IdToDocs.Find(string(id))
	// fmt.Println(1)
	// fmt.Println(byteArr)
	// fmt.Println(2)

	return byteArrAsRB(byteArr)
}

func (ii *InvertedIndex) WordOccurrence(word string) []uint32 {
	return ii.wordAsRB(ii.lemmatizer.Lemma(word)).ToArray()
}

func (ii *InvertedIndex) Or(word1, word2 string) []uint32 {
	rb1 := ii.wordAsRB(ii.lemmatizer.Lemma(word1))
	rb2 := ii.wordAsRB(ii.lemmatizer.Lemma(word2))
	rb1.Or(rb2)
	return rb1.ToArray()
}

func (ii *InvertedIndex) And(word1, word2 string) []uint32 {
	rb1 := ii.wordAsRB(ii.lemmatizer.Lemma(word1))
	rb2 := ii.wordAsRB(ii.lemmatizer.Lemma(word2))
	rb1.And(rb2)
	return rb1.ToArray()
}

func (ii *InvertedIndex) Diff(word1, word2 string) []uint32 {
	rb1 := ii.wordAsRB(ii.lemmatizer.Lemma(word1))
	rb2 := ii.wordAsRB(ii.lemmatizer.Lemma(word2))
	rb1.AndNot(rb2)
	return rb1.ToArray()
}

// TODO
/*
func (ii *InvertedIndex) GetByPrefix(prefix string) []int {
	prefix2 := []byte(prefix)
	prefix2[len(prefix2)-1]++
	ii.kv.FindRange(prefix, string(prefix2))
	return ii.rb.FromRBToIntSlice(ii.kv.Find(prefix))
}

// TODO
func (ii *InvertedIndex) GetByWildcard(wc string) []int {
	return ii.rb.FromRBToIntSlice(ii.kv.Find(wc))
}

// TODO
func (ii *InvertedIndex) GetByIntRange(n1, n2 int) []int {

	return ii.getByIntRangeRec(n1, n2, 31)
}
func (ii *InvertedIndex) getByIntRangeRec(n1, n2 int, bitnum int) []int {
	if bitnum == -1 {
		return []int{}
	}
	return []int{}

		if n1&(1<<bitnum) != 0 {
			// both 0
			return ii.rb.Diff(ii.getByIntRangeRec(n1, n2, bitnum-1), ii.kv.Find("$Bit" + bitnum))
		}
		if n1&(1<<bitnum) != 0 {
			// both 0
			return ii.rb.Diff(ii.getByIntRangeRec(n1, n2, bitnum-1), ii.kv.Find("$Byte1"))
		}

}


// TODO
func (ii *InvertedIndex) GetByDateRange(wc string) []int {
	return ii.rb.FromRBToIntSlice(ii.kv.Find(wc))
}
*/
