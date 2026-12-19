package reflect

import "internal/reflectlite"

func DeepEqual(x, y any) bool {
	return reflectlite.DeepEqual(x, y)
}
