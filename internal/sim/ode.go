package sim

// Deriv computes dy/dt at time t for state y, writing the result into dydt.
type Deriv func(t float64, y, dydt []float64)

// RK4 is a reusable classical fourth-order Runge–Kutta integrator. Its scratch
// buffers are kept between calls to avoid allocation in the inner loop.
type RK4 struct{ k1, k2, k3, k4, tmp []float64 }

func (r *RK4) ensure(n int) {
	if len(r.k1) == n {
		return
	}
	r.k1, r.k2, r.k3, r.k4, r.tmp =
		make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
}

// Step advances y in place by one step of size h.
func (r *RK4) Step(f Deriv, t, h float64, y []float64) {
	r.ensure(len(y))
	f(t, y, r.k1)
	for i := range y {
		r.tmp[i] = y[i] + 0.5*h*r.k1[i]
	}
	f(t+0.5*h, r.tmp, r.k2)
	for i := range y {
		r.tmp[i] = y[i] + 0.5*h*r.k2[i]
	}
	f(t+0.5*h, r.tmp, r.k3)
	for i := range y {
		r.tmp[i] = y[i] + h*r.k3[i]
	}
	f(t+h, r.tmp, r.k4)
	for i := range y {
		y[i] += h / 6 * (r.k1[i] + 2*r.k2[i] + 2*r.k3[i] + r.k4[i])
	}
}
