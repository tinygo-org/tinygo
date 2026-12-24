package main

import "reflect"

type sensor struct{ raw int }

func (s sensor) Celsius() int       { return s.raw / 10 }
func (s sensor) Scaled(k int) int   { return s.raw * k }
func (s *sensor) Calibrate(off int) { s.raw += off }
func (s sensor) Name() string       { return "temp" }

func main() {
	s := &sensor{raw: 215}
	v := reflect.ValueOf(s)
	for i := 0; i < v.NumMethod(); i++ {
		m := v.Method(i)
		var args []reflect.Value
		if m.Type().NumIn() == 1 {
			args = []reflect.Value{reflect.ValueOf(3)}
		}
		for _, r := range m.Call(args) {
			println(v.Type().Method(i).Name, r.Interface())
		}
	}
}
