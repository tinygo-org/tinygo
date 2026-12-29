package main

// This program compares the picolibc math functions with the correctly rounded results.

import (
	"math"
	"unsafe"
)

//export sin
func csin(x float64) float64

//export cos
func ccos(x float64) float64

//export tan
func ctan(x float64) float64

//export asin
func casin(x float64) float64

//export acos
func cacos(x float64) float64

//export atan
func catan(x float64) float64

//export sinh
func csinh(x float64) float64

//export cosh
func ccosh(x float64) float64

//export tanh
func ctanh(x float64) float64

//export asinh
func casinh(x float64) float64

//export acosh
func cacosh(x float64) float64

//export atanh
func catanh(x float64) float64

//export exp
func cexp(x float64) float64

//export exp2
func cexp2(x float64) float64

//export expm1
func cexpm1(x float64) float64

//export log
func clog(x float64) float64

//export log2
func clog2(x float64) float64

//export log10
func clog10(x float64) float64

//export log1p
func clog1p(x float64) float64

//export sqrt
func csqrt(x float64) float64

//export cbrt
func ccbrt(x float64) float64

//export erf
func cerf(x float64) float64

//export erfc
func cerfc(x float64) float64

//export tgamma
func ctgamma(x float64) float64

//export ceil
func cceil(x float64) float64

//export floor
func cfloor(x float64) float64

//export trunc
func ctrunc(x float64) float64

//export round
func cround(x float64) float64

//export rint
func crint(x float64) float64

//export j0
func cj0(x float64) float64

//export j1
func cj1(x float64) float64

//export y0
func cy0(x float64) float64

//export y1
func cy1(x float64) float64

//export pow
func cpow(x, y float64) float64

//export atan2
func catan2(x, y float64) float64

//export hypot
func chypot(x, y float64) float64

//export fmod
func cfmod(x, y float64) float64

//export remainder
func cremainder(x, y float64) float64

//export fmin
func cfmin(x, y float64) float64

//export fmax
func cfmax(x, y float64) float64

//export fdim
func cfdim(x, y float64) float64

//export copysign
func ccopysign(x, y float64) float64

//export sinf
func csinf(x float32) float32

//export cosf
func ccosf(x float32) float32

//export tanf
func ctanf(x float32) float32

//export asinf
func casinf(x float32) float32

//export acosf
func cacosf(x float32) float32

//export atanf
func catanf(x float32) float32

//export sinhf
func csinhf(x float32) float32

//export coshf
func ccoshf(x float32) float32

//export tanhf
func ctanhf(x float32) float32

//export asinhf
func casinhf(x float32) float32

//export acoshf
func cacoshf(x float32) float32

//export atanhf
func catanhf(x float32) float32

//export expf
func cexpf(x float32) float32

//export exp2f
func cexp2f(x float32) float32

//export expm1f
func cexpm1f(x float32) float32

//export logf
func clogf(x float32) float32

//export log2f
func clog2f(x float32) float32

//export log10f
func clog10f(x float32) float32

//export log1pf
func clog1pf(x float32) float32

//export sqrtf
func csqrtf(x float32) float32

//export cbrtf
func ccbrtf(x float32) float32

//export erff
func cerff(x float32) float32

//export erfcf
func cerfcf(x float32) float32

//export tgammaf
func ctgammaf(x float32) float32

//export ceilf
func cceilf(x float32) float32

//export floorf
func cfloorf(x float32) float32

//export truncf
func ctruncf(x float32) float32

//export roundf
func croundf(x float32) float32

//export rintf
func crintf(x float32) float32

//export j0f
func cj0f(x float32) float32

//export j1f
func cj1f(x float32) float32

//export y0f
func cy0f(x float32) float32

//export y1f
func cy1f(x float32) float32

//export powf
func cpowf(x, y float32) float32

//export atan2f
func catan2f(x, y float32) float32

//export hypotf
func chypotf(x, y float32) float32

//export fmodf
func cfmodf(x, y float32) float32

//export remainderf
func cremainderf(x, y float32) float32

//export fminf
func cfminf(x, y float32) float32

//export fmaxf
func cfmaxf(x, y float32) float32

//export fdimf
func cfdimf(x, y float32) float32

//export copysignf
func ccopysignf(x, y float32) float32

var double1 = []struct {
	name string
	fn   func(x float64) float64
	x    float64
	want uint64
}{
	{"sin", csin, 0.5, 0x3fdeaee8744b05f0},
	{"sin", csin, -3, 0xbfc210386db6d55b},
	{"sin", csin, 100, 0xbfe03425b78c4db8},
	{"cos", ccos, 0.5, 0x3fec1528065b7d50},
	{"cos", ccos, -3, 0xbfefae04be85e5d2},
	{"cos", ccos, 100, 0x3feb981dbf665fdf},
	{"tan", ctan, 0.5, 0x3fe17b4f5bf3474a},
	{"tan", ctan, -3, 0x3fc23ef71254b86f},
	{"tan", ctan, 100, 0xbfe2ca74d62b5d38},
	{"asin", casin, 0.25, 0x3fd02be9ce0b87cd},
	{"asin", casin, -0.75, 0xbfeb235315c680dc},
	{"acos", cacos, 0.25, 0x3ff51700e0c14b25},
	{"acos", cacos, -0.75, 0x400359d26f93b6c3},
	{"atan", catan, 0.25, 0x3fcf5b75f92c80dd},
	{"atan", catan, -3, 0xbff3fc176b7a8560},
	{"sinh", csinh, 0.25, 0x3fd02accd9d08102},
	{"sinh", csinh, -3, 0xc0240926e70949ae},
	{"cosh", ccosh, 0.25, 0x3ff080ab05ca6146},
	{"cosh", ccosh, -3, 0x402422a497d6185e},
	{"tanh", ctanh, 0.25, 0x3fcf597ea69a1c86},
	{"tanh", ctanh, -3, 0xbfefd77d111a0b00},
	{"asinh", casinh, 0.25, 0x3fcfacfb2399e637},
	{"asinh", casinh, -3, 0xbffd185b507edc0e},
	{"asinh", casinh, 1000, 0x401e67530a363e15},
	{"acosh", cacosh, 1.25, 0x3fe62e42fefa39ef},
	{"acosh", cacosh, 3, 0x3ffc34366179d427},
	{"acosh", cacosh, 1000, 0x401e6752e8a84ed4},
	{"atanh", catanh, 0.25, 0x3fd058aefa811452},
	{"atanh", catanh, -0.75, 0xbfef2272ae325a57},
	{"exp", cexp, 0.5, 0x3ffa61298e1e069c},
	{"exp", cexp, -3, 0x3fa97db0ccceb0af},
	{"exp", cexp, 20, 0x41bceb088b68e804},
	{"exp2", cexp2, 0.5, 0x3ff6a09e667f3bcd},
	{"exp2", cexp2, -3.25, 0x3fbae89f995ad3ad},
	{"expm1", cexpm1, 0.25, 0x3fd22d78f0fa061a},
	{"expm1", cexpm1, -3, 0xbfee6824f33314f5},
	{"log", clog, 0.5, 0xbfe62e42fefa39ef},
	{"log", clog, 3, 0x3ff193ea7aad030b},
	{"log", clog, 1000, 0x401ba18a998fffa0},
	{"log2", clog2, 0.75, 0xbfda8ff971810a5e},
	{"log2", clog2, 3, 0x3ff95c01a39fbd68},
	{"log10", clog10, 0.5, 0xbfd34413509f79ff},
	{"log10", clog10, 3, 0x3fde8927964fd5fd},
	{"log1p", clog1p, 0.25, 0x3fcc8ff7c79a9a22},
	{"log1p", clog1p, -0.75, 0xbff62e42fefa39ef},
	{"log1p", clog1p, 1000, 0x401ba2909ce4f864},
	{"sqrt", csqrt, 2, 0x3ff6a09e667f3bcd},
	{"sqrt", csqrt, 0.75, 0x3febb67ae8584caa},
	{"cbrt", ccbrt, 2, 0x3ff428a2f98d728b},
	{"cbrt", ccbrt, -0.75, 0xbfed12ed0af1a27f},
	{"erf", cerf, 0.25, 0x3fd1af54e232d609},
	{"erf", cerf, -1.5, 0xbfeeea5557137ae0},
	{"erf", cerf, 3, 0x3fefffd1ac4135f9},
	{"erfc", cerfc, 0.25, 0x3fe728558ee694fc},
	{"erfc", cerfc, -1.5, 0x3fff752aab89bd70},
	{"erfc", cerfc, 3, 0x3ef729df6503422a},
	{"tgamma", ctgamma, 0.5, 0x3ffc5bf891b4ef6b},
	{"tgamma", ctgamma, 4.5, 0x40274371e7866c65},
	{"tgamma", ctgamma, -1.5, 0x4002e7fb0bcdf4f2},
	{"ceil", cceil, 2.5, 0x4008000000000000},
	{"ceil", cceil, -2.5, 0xc000000000000000},
	{"floor", cfloor, 2.5, 0x4000000000000000},
	{"floor", cfloor, -2.5, 0xc008000000000000},
	{"trunc", ctrunc, 2.5, 0x4000000000000000},
	{"trunc", ctrunc, -2.5, 0xc000000000000000},
	{"round", cround, 2.5, 0x4008000000000000},
	{"round", cround, -2.5, 0xc008000000000000},
	{"rint", crint, 2.5, 0x4000000000000000},
	{"rint", crint, -3.5, 0xc010000000000000},
}

var doubleBessel = []struct {
	name string
	fn   func(x float64) float64
	x    float64
	want uint64
}{
	{"j0", cj0, 0.5, 0x3fee07f1d54c3f34},
	{"j0", cj0, 3, 0xbfd0a4b0f4642392},
	{"j0", cj0, 10, 0xbfcf7ad2b89e1e54},
	{"j1", cj1, 0.5, 0x3fcf02a71f4870d7},
	{"j1", cj1, 3, 0x3fd5b324589238d0},
	{"j1", cj1, 10, 0x3fa6420f4e200911},
	{"y0", cy0, 0.5, 0xbfdc72feb3b7b8a2},
	{"y0", cy0, 3, 0x3fd81e4f8120242a},
	{"y0", cy0, 10, 0x3fac80ee65a05c59},
	{"y1", cy1, 0.5, 0xbff78b26a2b7c4df},
	{"y1", cy1, 3, 0x3fd4c7773d150462},
	{"y1", cy1, 10, 0x3fcfdfbcc7958f3c},
}

var double2 = []struct {
	name string
	fn   func(x, y float64) float64
	x, y float64
	want uint64
}{
	{"pow", cpow, 2, 0.5, 0x3ff6a09e667f3bcd},
	{"pow", cpow, 1.5, -3, 0x3fd2f684bda12f68},
	{"pow", cpow, 10, 5, 0x40f86a0000000000},
	{"atan2", catan2, 1, 2, 0x3fddac670561bb4f},
	{"atan2", catan2, -1, -2, 0xc0056c6e7397f5ae},
	{"hypot", chypot, 3, 4, 0x4014000000000000},
	{"hypot", chypot, 0.5, 0.75, 0x3fecd82b446159f3},
	{"fmod", cfmod, 7, 2.5, 0x4000000000000000},
	{"fmod", cfmod, -7, 2.5, 0xc000000000000000},
	{"remainder", cremainder, 7, 2.5, 0xbfe0000000000000},
	{"remainder", cremainder, -7, 2.5, 0x3fe0000000000000},
	{"fmin", cfmin, 1, -2, 0xc000000000000000},
	{"fmax", cfmax, 1, -2, 0x3ff0000000000000},
	{"fdim", cfdim, 3, 1, 0x4000000000000000},
	{"copysign", ccopysign, 1, -2, 0xbff0000000000000},
}

var single1 = []struct {
	name string
	fn   func(x float32) float32
	x    float32
	want uint32
}{
	{"sinf", csinf, 0.5, 0x3ef57744},
	{"sinf", csinf, -3, 0xbe1081c3},
	{"sinf", csinf, 100, 0xbf01a12e},
	{"cosf", ccosf, 0.5, 0x3f60a940},
	{"cosf", ccosf, -3, 0xbf7d7026},
	{"cosf", ccosf, 100, 0x3f5cc0ee},
	{"tanf", ctanf, 0.5, 0x3f0bda7b},
	{"tanf", ctanf, -3, 0x3e11f7b9},
	{"tanf", ctanf, 100, 0xbf1653a7},
	{"asinf", casinf, 0.25, 0x3e815f4e},
	{"asinf", casinf, -0.75, 0xbf591a99},
	{"acosf", cacosf, 0.25, 0x3fa8b807},
	{"acosf", cacosf, -0.75, 0x401ace93},
	{"atanf", catanf, 0.25, 0x3e7adbb0},
	{"atanf", catanf, -3, 0xbf9fe0bb},
	{"sinhf", csinhf, 0.25, 0x3e815667},
	{"sinhf", csinhf, -3, 0xc1204937},
	{"coshf", ccoshf, 0.25, 0x3f840558},
	{"coshf", ccoshf, -3, 0x41211525},
	{"tanhf", ctanhf, 0.25, 0x3e7acbf5},
	{"tanhf", ctanhf, -3, 0xbf7ebbe9},
	{"asinhf", casinhf, 0.25, 0x3e7d67d9},
	{"asinhf", casinhf, -3, 0xbfe8c2db},
	{"asinhf", casinhf, 1000, 0x40f33a98},
	{"acoshf", cacoshf, 1.25, 0x3f317218},
	{"acoshf", cacoshf, 3, 0x3fe1a1b3},
	{"acoshf", cacoshf, 1000, 0x40f33a97},
	{"atanhf", catanhf, 0.25, 0x3e82c578},
	{"atanhf", catanhf, -0.75, 0xbf791395},
	{"expf", cexpf, 0.5, 0x3fd3094c},
	{"expf", cexpf, -3, 0x3d4bed86},
	{"expf", cexpf, 20, 0x4de75844},
	{"exp2f", cexp2f, 0.5, 0x3fb504f3},
	{"exp2f", cexp2f, -3.25, 0x3dd744fd},
	{"expm1f", cexpm1f, 0.25, 0x3e916bc8},
	{"expm1f", cexpm1f, -3, 0xbf734128},
	{"logf", clogf, 0.5, 0xbf317218},
	{"logf", clogf, 3, 0x3f8c9f54},
	{"logf", clogf, 1000, 0x40dd0c55},
	{"log2f", clog2f, 0.75, 0xbed47fcc},
	{"log2f", clog2f, 3, 0x3fcae00d},
	{"log10f", clog10f, 0.5, 0xbe9a209b},
	{"log10f", clog10f, 3, 0x3ef4493d},
	{"log1pf", clog1pf, 0.25, 0x3e647fbe},
	{"log1pf", clog1pf, -0.75, 0xbfb17218},
	{"log1pf", clog1pf, 1000, 0x40dd1485},
	{"sqrtf", csqrtf, 2, 0x3fb504f3},
	{"sqrtf", csqrtf, 0.75, 0x3f5db3d7},
	{"cbrtf", ccbrtf, 2, 0x3fa14518},
	{"cbrtf", ccbrtf, -0.75, 0xbf689768},
	{"erff", cerff, 0.25, 0x3e8d7aa7},
	{"erff", cerff, -1.5, 0xbf7752ab},
	{"erff", cerff, 3, 0x3f7ffe8d},
	{"erfcf", cerfcf, 0.25, 0x3f3942ac},
	{"erfcf", cerfcf, -1.5, 0x3ffba955},
	{"erfcf", cerfcf, 3, 0x37b94efb},
	{"tgammaf", ctgammaf, 0.5, 0x3fe2dfc5},
	{"tgammaf", ctgammaf, 4.5, 0x413a1b8f},
	{"tgammaf", ctgammaf, -1.5, 0x40173fd8},
	{"ceilf", cceilf, 2.5, 0x40400000},
	{"ceilf", cceilf, -2.5, 0xc0000000},
	{"floorf", cfloorf, 2.5, 0x40000000},
	{"floorf", cfloorf, -2.5, 0xc0400000},
	{"truncf", ctruncf, 2.5, 0x40000000},
	{"truncf", ctruncf, -2.5, 0xc0000000},
	{"roundf", croundf, 2.5, 0x40400000},
	{"roundf", croundf, -2.5, 0xc0400000},
	{"rintf", crintf, 2.5, 0x40000000},
	{"rintf", crintf, -3.5, 0xc0800000},
}

var singleBessel = []struct {
	name string
	fn   func(x float32) float32
	x    float32
	want uint32
}{
	{"j0f", cj0f, 0.5, 0x3f703f8f},
	{"j0f", cj0f, 3, 0xbe852588},
	{"j0f", cj0f, 10, 0xbe7bd696},
	{"j1f", cj1f, 0.5, 0x3e781539},
	{"j1f", cj1f, 3, 0x3ead9923},
	{"j1f", cj1f, 10, 0x3d32107a},
	{"y0f", cy0f, 0.5, 0xbee397f6},
	{"y0f", cy0f, 3, 0x3ec0f27c},
	{"y0f", cy0f, 10, 0x3d640773},
	{"y1f", cy1f, 0.5, 0xbfbc5935},
	{"y1f", cy1f, 3, 0x3ea63bba},
	{"y1f", cy1f, 10, 0x3e7efde6},
}

var single2 = []struct {
	name string
	fn   func(x, y float32) float32
	x, y float32
	want uint32
}{
	{"powf", cpowf, 2, 0.5, 0x3fb504f3},
	{"powf", cpowf, 1.5, -3, 0x3e97b426},
	{"powf", cpowf, 10, 5, 0x47c35000},
	{"atan2f", catan2f, 1, 2, 0x3eed6338},
	{"atan2f", catan2f, -1, -2, 0xc02b6374},
	{"hypotf", chypotf, 3, 4, 0x40a00000},
	{"hypotf", chypotf, 0.5, 0.75, 0x3f66c15a},
	{"fmodf", cfmodf, 7, 2.5, 0x40000000},
	{"fmodf", cfmodf, -7, 2.5, 0xc0000000},
	{"remainderf", cremainderf, 7, 2.5, 0xbf000000},
	{"remainderf", cremainderf, -7, 2.5, 0x3f000000},
	{"fminf", cfminf, 1, -2, 0xc0000000},
	{"fmaxf", cfmaxf, 1, -2, 0x3f800000},
	{"fdimf", cfdimf, 3, 1, 0x40000000},
	{"copysignf", ccopysignf, 1, -2, 0xbf800000},
}

func main() {
	for _, t := range single1 {
		check32(t.name, t.fn(t.x), t.want)
	}
	for _, t := range single2 {
		check32(t.name, t.fn(t.x, t.y), t.want)
	}
	// AVR has too little flash for the other functions.
	if unsafe.Sizeof(uintptr(0)) > 2 {
		for _, t := range singleBessel {
			check32(t.name, t.fn(t.x), t.want)
		}
		for _, t := range double1 {
			check64(t.name, t.fn(t.x), t.want)
		}
		for _, t := range doubleBessel {
			check64(t.name, t.fn(t.x), t.want)
		}
		for _, t := range double2 {
			check64(t.name, t.fn(t.x, t.y), t.want)
		}
	}
	println("done")
}

const maxULP = 4

func check64(name string, got float64, want uint64) {
	if d := int64(math.Float64bits(got) - want); d > maxULP || d < -maxULP {
		println(name, "got", math.Float64bits(got), "want", want)
	}
}

func check32(name string, got float32, want uint32) {
	if d := int32(math.Float32bits(got) - want); d > maxULP || d < -maxULP {
		println(name, "got", math.Float32bits(got), "want", want)
	}
}
