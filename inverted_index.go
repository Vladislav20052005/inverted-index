package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"
	"reflect"
	"slices"
	"strings"
	"time"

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

type KeyValue interface {
	Find(key string) []byte
	FindRange(key1, key2 string) ([]string, [][]byte)
	Insert(key string, value []byte)
}

type InvertedIndex struct {
	IdToDocs  KeyValue
	WordToId  KeyValue
	IdToWord  KeyValue
	KGramToId KeyValue

	lemmatizer *golem.Lemmatizer

	kGramSizes []int

	idDocCtr  uint32
	idWordCtr uint32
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

func (ii *InvertedIndex) kGramGet(k int, word string) (kGrams []string) {
	word = "$" + word + "$"
	kGrams = make([]string, len(word)-k+1)
	for i := range len(kGrams) {
		kGrams = append(kGrams, word[i:i+k])
	}
	return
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

	onCollisionBPlus := func(v1, v2 []byte) []byte {
		rb1 := byteArrAsRB(v1)
		rb2 := byteArrAsRB(v2)
		rb1.Or(rb2)

		ret := rbAsByteArr(rb1)
		ret = append(ret, 0)
		return ret
	}

	onCollisionLSM := func(v1, v2 []byte) []byte {
		return onCollisionBPlus(v1[:len(v2)-1], v2[:len(v2)-1])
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
			onCollisionLSM,
		),
		trees.CreateBPlusTree(10, nil),
		trees.CreateBPlusTree(10, nil),
		trees.CreateBPlusTree(10, onCollisionBPlus),

		lemmatizer,
		[]int{2, 3},

		0, 0,
	}
}

func (ii *InvertedIndex) AddDocument(doc string) (docId uint32) {
	docId = ii.idDocCtr
	ii.idDocCtr++

	words := ii.Process(doc)

	for _, word := range words {
		wordId := ii.insertWordRB(word, roaring.BitmapOf(docId))
		for _, kGramSize := range ii.kGramSizes {
			for _, kGram := range ii.kGramGet(kGramSize, word) {
				ii.KGramToId.Insert(kGram, rbAsByteArr(roaring.BitmapOf(wordId)))
			}
		}
	}

	return
}

func (ii *InvertedIndex) AddDocumentWithDate(doc string, dates any) (docId uint32) {
	docId = ii.AddDocument(doc)

	addIntProp := func(name string, value uint64) {
		for bitnum := range 64 {
			if value&(1<<bitnum) != 0 {
				ii.insertWordRB(fmt.Sprintf("^%sBit%d", name, bitnum), roaring.BitmapOf(docId))
			}
		}
	}

	val := reflect.ValueOf(dates)
	if val.Kind() != reflect.Struct {
		log.Fatalf("not a struct in AddDocumentWithDate, %v", val.Kind())
	}

	for i := 0; i < val.NumField(); i++ {
		field := val.Field(i)
		if t, ok := field.Interface().(time.Time); !ok {
			log.Fatalf("not a time.Time field in AddDocumentWithDate, %v", field.Kind())
		} else {
			addIntProp(val.Type().Field(i).Name, uint64(t.Unix()/86400))
		}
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
	return docsIds
}

func (ii *InvertedIndex) wordAsRB(word string) *roaring.Bitmap {
	id := ii.WordToId.Find(word)
	byteArr := ii.IdToDocs.Find(string(id))
	return byteArrAsRB(byteArr)
}

func (ii *InvertedIndex) insertWordRB(word string, rb *roaring.Bitmap) uint32 {
	var wordId uint32
	wordIdBuf := ii.WordToId.Find(word)
	if wordIdBuf == nil {
		wordId = ii.idWordCtr
		ii.idWordCtr++
		ii.WordToId.Insert(word, uint32ToBytes(wordId))
		ii.IdToWord.Insert(string(uint32ToBytes(wordId)), []byte(word))
	} else {
		wordId = bytesToUint32(wordIdBuf)
	}
	ii.IdToDocs.Insert(string(uint32ToBytes(wordId)), rbAsByteArr(rb))
	return wordId
}

func (ii *InvertedIndex) Docs(word string) *roaring.Bitmap {
	return ii.wordAsRB(ii.lemmatizer.Lemma(word))
}

func (ii *InvertedIndex) Or(rb1, rb2 *roaring.Bitmap) *roaring.Bitmap {
	rb1.Or(rb2)
	return rb1
}

func (ii *InvertedIndex) And(rb1, rb2 *roaring.Bitmap) *roaring.Bitmap {
	rb1.And(rb2)
	return rb1
}

func (ii *InvertedIndex) Diff(rb1, rb2 *roaring.Bitmap) *roaring.Bitmap {
	rb1.AndNot(rb2)
	return rb1
}

func (ii *InvertedIndex) GetByPrefix(prefix string) ([]string, []uint32) {
	prefix2 := []byte(prefix)
	prefix2[len(prefix2)-1]++

	words, wordIds := ii.WordToId.FindRange(prefix, string(prefix2))
	docIds := make([]uint32, 0)

	for _, wordId := range wordIds {
		docIds = append(docIds, byteArrAsRB(ii.IdToDocs.Find(string(wordId))).ToArray()...)
	}
	docIds = slices.Compact(docIds)

	return words, docIds
}

func checkWildcard(wordNew, wc string) bool {
	splitFunc := func(r rune) bool {
		return strings.ContainsRune("*", r)
	}
	wordCurr := wordNew

	for _, substr := range strings.FieldsFunc(wc, splitFunc) {
		idx := strings.Index(wordCurr, substr)
		if idx == -1 {
			return false
		}
		wordCurr = wordCurr[idx:]
	}

	return true
}

func (ii *InvertedIndex) GetByWildcard(wc string) (words []string, docIds []uint32) {
	rbIds := roaring.New()
	firstKGram := true
	for _, kGramSize := range ii.kGramSizes {
		for _, kGram := range ii.kGramGet(kGramSize, wc) {
			if !strings.ContainsRune(kGram, '*') {
				rb := byteArrAsRB(ii.KGramToId.Find(kGram))
				if firstKGram {
					rbIds = rb
					firstKGram = false
					continue
				}
				rbIds.And(rb)
			}
		}
	}
	for _, wordId := range rbIds.ToArray() {
		wordNew := string(ii.IdToWord.Find(string(uint32ToBytes(wordId))))
		docIdsNew := byteArrAsRB(ii.IdToDocs.Find(string(uint32ToBytes(wordId)))).ToArray()
		if checkWildcard(wordNew, wc) {
			words = append(words, wordNew)
			docIds = append(docIds, docIdsNew...)
		}
	}
	return
}

func (ii *InvertedIndex) GetByIntRange(n1, n2 uint64, name string) *roaring.Bitmap {
	if n1 > n2 {
		log.Fatalf("%d is more than %d", n1, n2)
	}

	rb, inv := ii.getByIntRangeRec(n1, n2, name, 16)

	if inv {
		log.Fatal("inv")
	}

	return rb
}

func (ii *InvertedIndex) getByIntRangeRec(n1, n2 uint64, name string, bitnum int) (*roaring.Bitmap, bool) {
	if bitnum == -1 {
		return roaring.BitmapOf(), true
	}

	rbCurBit := ii.wordAsRB(fmt.Sprintf("^%sBit%d", name, bitnum))

	if n1&(1<<bitnum) == 0 && n2&(1<<bitnum) == 0 {
		// both 0
		rb1, inv := ii.getByIntRangeRec(n1, n2, name, bitnum-1)
		if !inv {
			rb1.AndNot(rbCurBit)
			return rb1, false
		}
		rb1.Or(rbCurBit)
		return rb1, true

	} else if n1&(1<<bitnum) != 0 && n2&(1<<bitnum) != 0 {
		// both 1
		rb1, inv := ii.getByIntRangeRec(n1, n2, name, bitnum-1)
		if !inv {
			rb1.And(rbCurBit)
			return rb1, false
		}
		rbCurBit.AndNot(rb1)
		return rbCurBit, false
	} else {
		if n1&(1<<bitnum) != 0 && n2&(1<<bitnum) == 0 {
			n1, n2 = n2, n1
		}
		sep := uint64(1 << bitnum)
		rb1, inv1 := ii.getByIntRangeRec(n1, sep-1, name, bitnum-1)
		if !inv1 {
			rb1.AndNot(rbCurBit)
		} else {
			rb1.Or(rbCurBit)
		}
		rb2, inv2 := ii.getByIntRangeRec(sep, n2, name, bitnum-1)
		if !inv2 {
			rb2.And(rbCurBit)
		} else {
			rbCurBit.AndNot(rb2)
			rb2 = rbCurBit
			inv2 = false
		}
		if !inv1 && !inv2 {
			rb1.Or(rb2)
			return rb1, false
		} else if inv1 && !inv2 {
			rb1.AndNot(rb2)
			return rb1, true
		} else if !inv1 && inv2 {
			rb2.AndNot(rb1)
			return rb2, true
		} else {
			rb1.And(rb2)
			return rb1, true
		}
	}

}

func (ii *InvertedIndex) GetByDateRange(t1, t2 time.Time, name string) *roaring.Bitmap {
	return ii.GetByIntRange(uint64(t1.Unix()/86400), uint64(t2.Unix()/86400), name)
}
