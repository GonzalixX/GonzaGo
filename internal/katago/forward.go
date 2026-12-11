package katago

// Activations are HWC: act[pos*channels + c], pos = y*size + x.

// applyConv computes out = conv(in) for a size×size board with zero padding.
// Each output is accumulated in a fixed order (ky, kx, ic) and every product
// is rounded explicitly, so the result is bit-identical on every platform.
func applyConv(c *conv, in []float32, size int) []float32 {
	out := make([]float32, size*size*c.out)
	r := c.k / 2
	kin := c.k * c.in
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			o := out[(y*size+x)*c.out : (y*size+x+1)*c.out]
			for oc := range o {
				wo := c.w[oc*c.k*kin : (oc+1)*c.k*kin]
				var s float32
				for ky := 0; ky < c.k; ky++ {
					yy := y + ky - r
					if yy < 0 || yy >= size {
						continue
					}
					for kx := 0; kx < c.k; kx++ {
						xx := x + kx - r
						if xx < 0 || xx >= size {
							continue
						}
						w := wo[(ky*c.k+kx)*c.in : (ky*c.k+kx+1)*c.in]
						a := in[(yy*size+xx)*c.in : (yy*size+xx+1)*c.in]
						a = a[:len(w)]
						for i, wi := range w {
							s += float32(wi * a[i])
						}
					}
				}
				o[oc] = s
			}
		}
	}
	return out
}

func applyMatMul(m *matmul, in []float32) []float32 {
	out := make([]float32, m.out)
	for oc := range out {
		w := m.w[oc*m.in : (oc+1)*m.in]
		var s float32
		for i, wi := range w {
			s += float32(wi * in[i])
		}
		out[oc] = s
	}
	return out
}

// bnRelu returns relu(x*scale + bias) per channel.
func bnRelu(b *bn, in []float32) []float32 {
	n := len(b.scale)
	out := make([]float32, len(in))
	for i, v := range in {
		c := i % n
		v = float32(v*b.scale[c]) + b.bias[c]
		if v < 0 {
			v = 0
		}
		out[i] = v
	}
	return out
}

// gpool returns [mean, mean*(sqrt(area)-14)*0.1, max] per channel, as in
// KataGo's poolRowsGPool with a full mask (sqrt(area) is exactly size).
func gpool(in []float32, channels, size int) []float32 {
	out := make([]float32, 3*channels)
	mean, scaled, max := out[:channels], out[channels:2*channels], out[2*channels:]
	for c := range max {
		max[c] = -1
	}
	for p := 0; p < size*size; p++ {
		row := in[p*channels : (p+1)*channels]
		for c, v := range row {
			mean[c] += v
			if v > max[c] {
				max[c] = v
			}
		}
	}
	div := float32(size * size)
	for c := range mean {
		m := mean[c] / div
		mean[c] = m
		scaled[c] = float32(float32(m*(float32(size)-14))) * 0.1
	}
	return out
}

// ownershipLogits runs the network and returns, for every point, the
// ownership logit from the point of view of the player to move (tanh of it is
// KataGo's ownership in [-1, 1]).
func (m *Model) ownershipLogits(spatial, global []float32, size int) []float32 {
	x := applyConv(&m.conv1, spatial, size)
	gb := applyMatMul(&m.ginput, global)
	c := len(gb)
	for i := range x {
		x[i] += gb[i%c]
	}
	for bi := range m.blocks {
		b := &m.blocks[bi]
		a := bnRelu(&b.pre, x)
		r := applyConv(&b.conv1, a, size)
		if b.gpool {
			g := bnRelu(&b.gbn, applyConv(&b.gconv, a, size))
			bias := applyMatMul(&b.gmul, gpool(g, b.gconv.out, size))
			for i := range r {
				r[i] += bias[i%len(bias)]
			}
		}
		r = applyConv(&b.conv2, bnRelu(&b.mid, r), size)
		for i := range x {
			x[i] += r[i]
		}
	}
	v := bnRelu(&m.v1bn, applyConv(&m.v1, bnRelu(&m.tip, x), size))
	return applyConv(&m.own, v, size)
}
