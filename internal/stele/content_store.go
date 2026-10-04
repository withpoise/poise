package stele

import (
	"container/list"
	"sync"
)

// keptContentLimit is how many bytes of file content a host keeps between
// compositions.
const keptContentLimit = 128 << 20

// contentStore keeps the content of files between compositions, with the
// stamp each had when it was read, up to a byte limit. The least recently
// used file goes first. A file that is not kept is read again and compared
// as before, so the limit changes speed, never an answer.
type contentStore struct {
	mutex   sync.Mutex
	limit   int
	size    int
	entries map[string]*list.Element
	recent  *list.List
}

type storedContent struct {
	path    string
	stamp   pathStamp
	content []byte
}

func newContentStore(limit int) *contentStore {
	return &contentStore{limit: limit, entries: map[string]*list.Element{}, recent: list.New()}
}

// lookup returns a file's kept content when its stamp is the one it had when
// the content was read. A store that is nil keeps nothing.
func (store *contentStore) lookup(path string, stamp pathStamp) ([]byte, bool) {
	if store == nil {
		return nil, false
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	element, kept := store.entries[path]
	if !kept {
		return nil, false
	}
	stored, _ := element.Value.(*storedContent)
	if stored.stamp != stamp {
		return nil, false
	}
	store.recent.MoveToFront(element)
	return stored.content, true
}

// keep stores a file's content under the stamp taken before it was read.
func (store *contentStore) keep(path string, stamp pathStamp, content []byte) {
	if store == nil || len(content) > store.limit {
		return
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if element, kept := store.entries[path]; kept {
		store.drop(element)
	}
	store.entries[path] = store.recent.PushFront(&storedContent{path: path, stamp: stamp, content: content})
	store.size += len(content)
	for store.size > store.limit {
		store.drop(store.recent.Back())
	}
}

func (store *contentStore) drop(element *list.Element) {
	stored, _ := element.Value.(*storedContent)
	store.size -= len(stored.content)
	delete(store.entries, stored.path)
	store.recent.Remove(element)
}

// bytes is how much content the store keeps.
func (store *contentStore) bytes() int {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.size
}
