package main

// Test simple operations with an int map

func makeIntMap() map[int]int {
	return make(map[int]int)
}

func makeIntMapWithSize() map[int]int {
	return make(map[int]int, 16)
}

func getInt(m map[int]int, k int) int {
	return m[k]
}

func getIntOk(m map[int]int, k int) (int, bool) {
	v, ok := m[k]
	return v, ok
}

func setInt(m map[int]int, k, v int) {
	m[k] = v
}

func deleteInt(m map[int]int, k int) {
	delete(m, k)
}

func iterInt(m map[int]int) (totalK, totalV int) {
	for k, v := range m {
		totalK += k
		totalV += v
	}
	return totalK, totalV
}

func mapLitInt() map[int]int {
	return map[int]int{
		1: 100,
		2: 200,
		3: 300,
	}
}

// String map get/delete has special functions to avoid capturing the string body

func getStringKey(m map[string]int, k string) int {
	return m[k]
}

func deleteStringKey(m map[string]int, k string) {
	delete(m, k)
}

// Test aggregate maps

type aggKey struct {
	arr [4]float32
	itf any
}

type aggVal struct {
	a float32
	b *int
}

type aggMap map[aggKey]aggVal

func makeAgg() aggMap {
	return make(aggMap, 19)
}

func getAgg(m aggMap, k aggKey) (aggVal, bool) {
	v, ok := m[k]
	return v, ok
}

func setAgg(m aggMap, k aggKey, v aggVal) {
	m[k] = v
}

func deleteAgg(m aggMap, k aggKey) {
	delete(m, k)
}

func iterAgg(m aggMap) (aggKey, aggVal) {
	var k aggKey
	var v aggVal
	for k, v = range m {
	}
	return k, v
}

// Regression test: collisionA and collisionB should have different hashmapType values

type collisionA struct{ _ int }
type collisionB struct{ x int }

func collisionRegression() (map[collisionA]struct{}, map[collisionB]struct{}) {
	return make(map[collisionA]struct{}), make(map[collisionB]struct{})
}
