package main

import (
	"reflect"
	"testing"
)

func TestSimple(t *testing.T) {
	ii := CreateInvertedIndex()
	ii.AddDocument("hello Tal.")
	ii.AddDocument("hello Sara.")
	ii.AddDocument("Tal and Sara")
	ii.AddDocument("hello, Tal and Sara!!")

	if !reflect.DeepEqual(ii.WordOccurrence("hello"), []uint32{0, 1, 3}) {
		t.Errorf("wo hello")
	}
	if !reflect.DeepEqual(ii.WordOccurrence("Tal"), []uint32{0, 2, 3}) {
		t.Errorf("wo Tal")
	}
	if !reflect.DeepEqual(ii.Or("Tal", "Sara"), []uint32{0, 1, 2, 3}) {
		t.Errorf("or Tal Sara")
	}
	if !reflect.DeepEqual(ii.And("Tal", "Sara"), []uint32{2, 3}) {
		t.Errorf("or Tal Sara")
	}
	if !reflect.DeepEqual(ii.Diff("Tal", "Sara"), []uint32{0}) {
		t.Errorf("or Tal Sara")
	}
	if !reflect.DeepEqual(ii.WordOccurrence(""), []uint32{}) {
		t.Errorf("or Tal Sara")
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

	result = ii.WordOccurrence("query")
	t.Log(result)
	if !reflect.DeepEqual(result, []uint32{1, 2}) {
		t.Errorf("wo query")
	}

	result = ii.Or("flexible", "have")
	t.Log(result)
	if !reflect.DeepEqual(result, []uint32{0, 1}) {
		t.Errorf("or flexible have")
	}

	result = ii.And("make", "binary")
	t.Log(result)
	if !reflect.DeepEqual(result, []uint32{2}) {
		t.Errorf("or make binary")
	}

	result = ii.Diff("difference", "between")
	t.Log(result)
	if !reflect.DeepEqual(result, []uint32{}) {
		t.Errorf("or difference between")
	}

	ii.AddDocument(
		`If your main data store is a relational database, and Elasticsearch is simply being used
as a search engine or as a way to improve performance, make your changes in the
database first and replicate those changes to Elasticsearch after they have succeeded.
This way, you benefit from the ACID transactions available in the database, and all
changes to Elasticsearch happen in the right order. Concurrency is dealt with in the
relational database.`)
	result = ii.WordOccurrence("Elasticsearch")
	t.Log(result)
	if !reflect.DeepEqual(result, []uint32{1, 3}) {
		t.Errorf("wo query")
	}

}
