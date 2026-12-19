package reflect

import "internal/reflectlite"

func Swapper(slice any) func(i, j int) {
	return reflectlite.Swapper(slice)
}
