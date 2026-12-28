//go:build none

// Small 32-bit and 64-bit division routines for AVR. The generic compiler-rt
// versions are about 10 KB together on AVR, these are under 3 KB.

typedef unsigned long long du_int;
typedef long long di_int;
typedef unsigned long su_int;
typedef long si_int;

static su_int udivmod32(su_int a, su_int b, su_int *rem) {
	su_int r = 0;
	int n = 32;
	// Whole bytes that keep r below b give zero quotient bits.
	while (n > 0 && (r >> 24) == 0 && ((r << 8) | (a >> 24)) < b) {
		r = (r << 8) | (a >> 24);
		a <<= 8;
		n -= 8;
	}
	for (int i = 0; i < n; i++) {
		r = (r << 1) | (a >> 31);
		a <<= 1;
		if (r >= b) {
			r -= b;
			a |= 1;
		}
	}
	*rem = r;
	return a;
}

static si_int divmod32(si_int a, si_int b, si_int *rem) {
	su_int ua = a < 0 ? -(su_int)a : (su_int)a;
	su_int ub = b < 0 ? -(su_int)b : (su_int)b;
	su_int r;
	su_int q = udivmod32(ua, ub, &r);
	*rem = (si_int)(a < 0 ? -r : r);
	return (si_int)((a < 0) != (b < 0) ? -q : q);
}

// LLVM calls these two for 32-bit division on AVR. The quotient is returned in
// the low half and the remainder in the high half.
du_int __udivmodsi4(su_int a, su_int b) {
	su_int r;
	su_int q = udivmod32(a, b, &r);
	return q | (du_int)r << 32;
}

du_int __divmodsi4(si_int a, si_int b) {
	si_int r;
	si_int q = divmod32(a, b, &r);
	return (su_int)q | (du_int)(su_int)r << 32;
}

su_int __udivsi3(su_int a, su_int b) {
	su_int r;
	return udivmod32(a, b, &r);
}

su_int __umodsi3(su_int a, su_int b) {
	su_int r;
	udivmod32(a, b, &r);
	return r;
}

si_int __divsi3(si_int a, si_int b) {
	si_int r;
	return divmod32(a, b, &r);
}

si_int __modsi3(si_int a, si_int b) {
	si_int r;
	divmod32(a, b, &r);
	return r;
}

du_int __udivmoddi4(du_int a, du_int b, du_int *rem) {
	if (((a | b) >> 32) == 0) {
		su_int r;
		su_int q = udivmod32((su_int)a, (su_int)b, &r);
		if (rem)
			*rem = r;
		return q;
	}
	int n = 64;
	if ((b >> 32) == 0) {
		// The remainder stays below b, so 32 bits plus a carry are enough.
		su_int r = 0, d = (su_int)b;
		while (n > 0 && (r >> 24) == 0 && ((r << 8) | (su_int)(a >> 56)) < d) {
			r = (r << 8) | (su_int)(a >> 56);
			a <<= 8;
			n -= 8;
		}
		for (int i = 0; i < n; i++) {
			su_int carry = r >> 31;
			r = (r << 1) | (su_int)(a >> 63);
			a <<= 1;
			if (carry || r >= d) {
				r -= d;
				a |= 1;
			}
		}
		if (rem)
			*rem = r;
		return a;
	}
	du_int r = 0;
	while (n > 0 && (r >> 56) == 0 && ((r << 8) | (a >> 56)) < b) {
		r = (r << 8) | (a >> 56);
		a <<= 8;
		n -= 8;
	}
	for (int i = 0; i < n; i++) {
		r = (r << 1) | (a >> 63);
		a <<= 1;
		if (r >= b) {
			r -= b;
			a |= 1;
		}
	}
	if (rem)
		*rem = r;
	return a;
}

du_int __udivdi3(du_int a, du_int b) {
	return __udivmoddi4(a, b, 0);
}

du_int __umoddi3(du_int a, du_int b) {
	du_int r;
	__udivmoddi4(a, b, &r);
	return r;
}

di_int __divmoddi4(di_int a, di_int b, di_int *rem) {
	du_int ua = a < 0 ? -(du_int)a : (du_int)a;
	du_int ub = b < 0 ? -(du_int)b : (du_int)b;
	du_int r;
	du_int q = __udivmoddi4(ua, ub, &r);
	if ((a < 0) != (b < 0))
		q = -q;
	if (a < 0)
		r = -r;
	if (rem)
		*rem = (di_int)r;
	return (di_int)q;
}

di_int __divdi3(di_int a, di_int b) {
	return __divmoddi4(a, b, 0);
}

di_int __moddi3(di_int a, di_int b) {
	di_int r;
	__divmoddi4(a, b, &r);
	return r;
}
