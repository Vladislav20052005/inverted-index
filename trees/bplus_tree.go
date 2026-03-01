package trees

import (
	"iter"
	"sync"
)

type node struct {
	leaf      bool
	keyNum    int
	keys      []string
	values    [][]byte
	c         []*node
	neighbour *node
	parent    *node
}

func createNode(maxSize int, leaf bool) *node {
	return &node{
		leaf,
		0,
		make([]string, maxSize),
		make([][]byte, maxSize),
		make([]*node, maxSize+1),
		nil,
		nil,
	}
}

type BPlusTree struct {
	t    int
	root *node
	size int

	mu sync.RWMutex

	onCollision func(v1, v2 []byte) []byte
}

func CreateBPlusTree(t int, onCollision func(v1, v2 []byte) []byte) *BPlusTree {
	if onCollision == nil {
		onCollision = func(v1, v2 []byte) []byte {
			return v1
		}
	}
	return &BPlusTree{t, createNode(2*t, true), 0, sync.RWMutex{}, onCollision}
}

func (tree *BPlusTree) findLeaf(key string) (*node, int, bool) {
	currNode := tree.root
	for !currNode.leaf {
		var nextNode *node

		for i := 0; i <= currNode.keyNum; i++ {
			currKey := currNode.keys[i]

			if key < currKey || i == currNode.keyNum {
				nextNode = currNode.c[i]
				break
			}
		}
		currNode = nextNode
	}
	for i := 0; i < currNode.keyNum; i++ {
		currKey := currNode.keys[i]
		if key == currKey {
			return currNode, i, true
		}
		if key < currKey {
			return currNode, i, false
		}
	}
	return currNode, currNode.keyNum, false
}

func (tree *BPlusTree) Find(key string) []byte {
	tree.mu.RLock()
	defer tree.mu.RUnlock()

	leaf, index, exact := tree.findLeaf(key)
	if exact {
		return leaf.values[index]
	}
	return nil
}

func (tree *BPlusTree) Insert(key string, value []byte) {
	tree.mu.Lock()
	defer tree.mu.Unlock()
	leaf, index, exact := tree.findLeaf(key)
	if exact {
		leaf.values[index] = tree.onCollision(value, leaf.values[index])
		return
	}

	for i := leaf.keyNum; i >= index+1; i-- {
		leaf.keys[i] = leaf.keys[i-1]
		leaf.values[i] = leaf.values[i-1]
	}

	leaf.keys[index] = key
	leaf.values[index] = value
	leaf.keyNum++

	if leaf.keyNum == 2*tree.t {
		tree.split(leaf)
	}
	tree.size++
}

func (tree *BPlusTree) split(currNode *node) {
	t := tree.t

	newNode := createNode(2*t, currNode.leaf)
	newNode.parent = currNode.parent

	var midKey string

	if currNode.leaf {
		newNode.neighbour = currNode.neighbour
		currNode.neighbour = newNode

		newNode.keyNum = t
		currNode.keyNum = t
		for i := 0; i < t; i++ {
			newNode.keys[i] = currNode.keys[i+t]
			newNode.values[i] = currNode.values[i+t]
		}
		midKey = newNode.keys[0]

	} else {
		newNode.keyNum = t - 1
		currNode.keyNum = t
		midKey = currNode.keys[t]

		for i := 0; i < t-1; i++ {
			newNode.keys[i] = currNode.keys[i+t+1]
		}

		for i := 0; i < t; i++ {
			newNode.c[i] = currNode.c[i+t+1]
			if newNode.c[i] != nil {
				newNode.c[i].parent = newNode
			}
		}

	}
	if currNode == tree.root {
		tree.root = createNode(2*tree.t, false)
		tree.root.keys[0] = midKey
		tree.root.c[0] = currNode
		tree.root.c[1] = newNode
		tree.root.keyNum = 1
		currNode.parent = tree.root
		newNode.parent = tree.root
	} else {
		newNode.parent = currNode.parent
		parent := currNode.parent

		pos := 0
		for (pos < parent.keyNum) && (parent.keys[pos] < midKey) {
			pos++
		}
		for i := parent.keyNum; i >= pos+1; i-- {
			parent.keys[i] = parent.keys[i-1]
		}
		for i := parent.keyNum + 1; i >= pos+2; i-- {
			parent.c[i] = parent.c[i-1]
		}
		parent.keys[pos] = midKey
		parent.c[pos+1] = newNode
		parent.keyNum++

		if parent.keyNum == 2*tree.t {
			tree.split(parent)
		}

	}
}

func (tree *BPlusTree) FindRange(key1, key2 string) (keys []string, values [][]byte) {
	tree.mu.RLock()
	defer tree.mu.RUnlock()
	keys, values = []string{}, [][]byte{}
	leaf, index, _ := tree.findLeaf(key1)
	currNode := leaf
	for ; ; currNode = currNode.neighbour {
		i := 0
		if currNode == leaf {
			i = index
		}
		for ; i < currNode.keyNum; i++ {
			if key2 <= currNode.keys[i] {
				return
			}
			keys = append(keys, currNode.keys[i])
			values = append(values, currNode.values[i])
		}
		if currNode.neighbour == nil {
			return
		}
	}
}

func (tree *BPlusTree) All() iter.Seq2[string, []byte] {
	return func(yield func(string, []byte) bool) {
		tree.mu.RLock()
		defer tree.mu.RUnlock()
		currNode := tree.root
		for ; !currNode.leaf; currNode = currNode.c[0] {
		}
		for ; ; currNode = currNode.neighbour {
			for i := 0; i < currNode.keyNum; i++ {
				if !yield(currNode.keys[i], currNode.values[i]) {
					return
				}
			}
			if currNode.neighbour == nil {
				break
			}
		}
	}
}

func (tree *BPlusTree) Size() int {
	tree.mu.RLock()
	defer tree.mu.RUnlock()
	return tree.size
}
