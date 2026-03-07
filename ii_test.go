package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/RoaringBitmap/roaring"
)

func TestSimple(t *testing.T) {
	ii := CreateInvertedIndex()
	ii.AddDocument("hello Tal.")
	ii.AddDocument("hello Sara.")
	ii.AddDocument("Tal and Sara")
	ii.AddDocument("hello, Tal and Sara!!")

	if !reflect.DeepEqual(ii.Docs("hello").ToArray(), []uint32{0, 1, 3}) {
		t.Errorf("Error")
	}
	if !reflect.DeepEqual(ii.Docs("Tal").ToArray(), []uint32{0, 2, 3}) {
		t.Errorf("Error")
	}
	if !reflect.DeepEqual(ii.Or(ii.Docs("Tal"), ii.Docs("Sara")).ToArray(), []uint32{0, 1, 2, 3}) {
		t.Errorf("Error")
	}
	if !reflect.DeepEqual(ii.And(ii.Docs("Tal"), ii.Docs("Sara")).ToArray(), []uint32{2, 3}) {
		t.Errorf("Error")
	}
	if !reflect.DeepEqual(ii.Diff(ii.Docs("Tal"), ii.Docs("Sara")).ToArray(), []uint32{0}) {
		t.Errorf("Error")
	}
	if !reflect.DeepEqual(ii.Docs("").ToArray(), []uint32{}) {
		t.Errorf("Error")
	}
}

func TestBig(t *testing.T) {
	ii := CreateInvertedIndex()
	ii.AddDocument(
		`Arrays can, of course, be empty. This is the equivalent of having zero values. In fact,
there is no way of storing a null value in Lucene, so a field with a null value is also
considered to be an empty field.`)
	ii.AddDocument(
		`The query DSL is a flexible, expressive search language that Elasticsearch uses to
expose most of the power of Lucene through a simple JSON interface. It is what you
should be using to write your queries in production. It makes your queries more flex
ible, more precise, easier to read, and easier to debug.`)

	ii.AddDocument(
		`Filters make a binary decision: should this document be included in the results list or
not? Queries, however, are more subtle. They decide not only whether to include a
document, but also how relevant that document is.`)

	var result []uint32

	result = ii.Docs("query").ToArray()
	t.Log(result)
	if !reflect.DeepEqual(result, []uint32{1, 2}) {
		t.Errorf("Error")
	}

	result = ii.Or(ii.Docs("flexible"), ii.Docs("have")).ToArray()
	t.Log(result)
	if !reflect.DeepEqual(result, []uint32{0, 1}) {
		t.Errorf("Error")
	}

	result = ii.And(ii.Docs("make"), ii.Docs("binary")).ToArray()
	t.Log(result)
	if !reflect.DeepEqual(result, []uint32{2}) {
		t.Errorf("Error")
	}

	result = ii.Diff(ii.Docs("difference"), ii.Docs("between")).ToArray()
	t.Log(result)
	if !reflect.DeepEqual(result, []uint32{}) {
		t.Errorf("Error")
	}

	ii.AddDocument(
		`If your main data store is a relational database, and Elasticsearch is simply being used
as a search engine or as a way to improve performance, make your changes in the
database first and replicate those changes to Elasticsearch after they have succeeded.
This way, you benefit from the ACID transactions available in the database, and all
changes to Elasticsearch happen in the right order. Concurrency is dealt with in the
relational database.`)
	result = ii.Docs("Elasticsearch").ToArray()
	t.Log(result)
	if !reflect.DeepEqual(result, []uint32{1, 3}) {
		t.Errorf("Error")
	}

}

func TestPrefix(t *testing.T) {
	ii := CreateInvertedIndex()
	ii.AddDocument("Tall building")
	ii.AddDocument("Hello, Tal")

	var resultWords []string
	var resultDocs []uint32

	resultWords, resultDocs = ii.GetByPrefix("ta")
	t.Log(resultWords, resultDocs)
	if !reflect.DeepEqual(resultWords, []string{"tal", "tall"}) || !reflect.DeepEqual(resultDocs, []uint32{1, 0}) {
		t.Errorf("Error")
	}

	ii.AddDocument("If your main data store is a relational database")
	ii.AddDocument("Filters make a binary decision: should this document")

	resultWords, resultDocs = ii.GetByPrefix("d")
	t.Log(resultWords, resultDocs)
	if !reflect.DeepEqual(resultWords, []string{"database", "datum", "decision", "document"}) || !reflect.DeepEqual(resultDocs, []uint32{2, 3}) {
		t.Errorf("Error")
	}

}

func TestKGram(t *testing.T) {
	ii := CreateInvertedIndex()

	ii.AddDocument("If your main data store is a relational database")
	ii.AddDocument("Filters make a binary decision: should this document")
	ii.AddDocument("Monday, moon, moonlight, monoon, raven, grave;")

	var resultWords []string
	var resultDocs []uint32

	resultWords, resultDocs = ii.GetByWildcard("dat*")
	t.Log(resultWords, resultDocs)
	if !reflect.DeepEqual(resultWords, []string{"datum", "database"}) || !reflect.DeepEqual(resultDocs, []uint32{0, 0}) {
		t.Errorf("Error")
	}

	resultWords, resultDocs = ii.GetByWildcard("*ment")
	t.Log(resultWords, resultDocs)
	if !reflect.DeepEqual(resultWords, []string{"document"}) || !reflect.DeepEqual(resultDocs, []uint32{1}) {
		t.Errorf("Error")
	}
	resultWords, resultDocs = ii.GetByWildcard("m*oon*")
	t.Log(resultWords, resultDocs)
	if !reflect.DeepEqual(resultWords, []string{"moon", "moonlight", "monoon"}) || !reflect.DeepEqual(resultDocs, []uint32{2, 2, 2}) {
		t.Errorf("Error")
	}

	resultWords, resultDocs = ii.GetByWildcard("*rav*")
	t.Log(resultWords, resultDocs)
	if !reflect.DeepEqual(resultWords, []string{"raven", "grave"}) || !reflect.DeepEqual(resultDocs, []uint32{2, 2}) {
		t.Errorf("Error")
	}

}

type DateStruct struct {
	Start time.Time
	End   time.Time
}

func TestDateSearch(t *testing.T) {
	ii := CreateInvertedIndex()
	ii.AddDocumentWithDate("Tall building", DateStruct{
		time.Date(2009, time.November, 10, 23, 0, 0, 0, time.UTC),
		time.Date(2012, time.November, 10, 23, 0, 0, 0, time.UTC),
	}) // 0
	ii.AddDocumentWithDate("hello Tal.", DateStruct{
		time.Date(2011, time.November, 10, 23, 0, 0, 0, time.UTC),
		time.Date(2012, time.April, 10, 23, 0, 0, 0, time.UTC),
	}) // 1
	ii.AddDocumentWithDate("hello Sara.", DateStruct{
		time.Date(2018, time.November, 10, 23, 0, 0, 0, time.UTC),
		time.Date(2019, time.November, 10, 23, 0, 0, 0, time.UTC),
	}) // 2
	ii.AddDocumentWithDate("Tal and Sara", DateStruct{
		time.Date(2005, time.November, 10, 23, 0, 0, 0, time.UTC),
		time.Date(2015, time.November, 10, 23, 0, 0, 0, time.UTC),
	}) // 3
	ii.AddDocumentWithDate("hello, Tal and Sara!!", DateStruct{
		time.Date(1999, time.November, 10, 23, 0, 0, 0, time.UTC),
		time.Date(2025, time.November, 10, 23, 0, 0, 0, time.UTC),
	}) // 4
	ii.AddDocumentWithDate("hello, Tal and Sara!!", DateStruct{
		time.Date(2018, time.November, 10, 23, 0, 0, 0, time.UTC),
		time.Date(2024, time.November, 10, 23, 0, 0, 0, time.UTC),
	}) // 5

	var result *roaring.Bitmap

	result = ii.And(
		ii.GetByDateRange(
			time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC),    // min
			time.Date(2003, time.November, 10, 23, 0, 0, 0, time.UTC), // from
			"Start"),
		ii.GetByDateRange(
			time.Date(2018, time.November, 10, 23, 0, 0, 0, time.UTC), // to
			time.Date(2050, time.January, 1, 0, 0, 0, 0, time.UTC),    // max
			"End"),
	)
	t.Log(result)
	if !reflect.DeepEqual(result.ToArray(), []uint32{4}) {
		t.Errorf("Error")
	}

	result = ii.GetByDateRange(
		time.Date(2009, time.November, 10, 23, 0, 0, 0, time.UTC),
		time.Date(2020, time.November, 10, 23, 0, 0, 0, time.UTC),
		"Start")
	t.Log(result)
	if !reflect.DeepEqual(result.ToArray(), []uint32{0, 1, 2, 5}) {
		t.Errorf("Error")
	}
}
