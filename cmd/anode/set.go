package main

type Set[T comparable] map[T]struct{}

func NewSet[T comparable]() Set[T] {
	return make(Set[T])
}

func (s Set[T]) Add(v T) {
	s[v] = struct{}{}
}

func (s Set[T]) Remove(v T) {
	delete(s, v)
}

func (s Set[T]) Contains(v T) bool {
	_, ok := s[v]
	return ok
}

func (s Set[T]) Len() int {
	return len(s)
}

/*
func main() {
	s := NewSet[string]()
	s.Add("a")
	s.Add("b")
	s.Add("a") // 重复添加无效

	fmt.Println(s.Contains("a")) // true
	fmt.Println(s.Len())         // 2
}
*/
