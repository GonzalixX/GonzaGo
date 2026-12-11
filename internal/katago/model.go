// Package katago runs the ownership head of a small KataGo network
// (model version 8, e.g. g170 b6c96) in pure Go.
//
// The forward pass is written so that every platform computes the same bits:
// float32 arithmetic in a fixed order, explicit float32() conversions on every
// product so the compiler cannot fuse multiply-adds (Go fuses on arm64), and
// no transcendental functions (their assembly versions differ between
// architectures). Both P2P clients therefore agree on the result.
package katago

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
)

// bn is a batch norm layer with mean/variance already merged:
// y = x*scale + bias.
type bn struct{ scale, bias []float32 }

// conv weights are laid out [out][ky][kx][in] so the innermost loop runs over
// contiguous input channels of the HWC activations.
type conv struct {
	k, in, out int
	w          []float32
}

// matmul weights are laid out [out][in].
type matmul struct {
	in, out int
	w       []float32
}

type block struct {
	gpool bool
	pre   bn
	conv1 conv   // regular conv (gpool blocks: trunk -> regular channels)
	gconv conv   // gpool blocks only: trunk -> gpool channels
	gbn   bn     // gpool blocks only
	gmul  matmul // gpool blocks only: 3*gpool -> regular channels
	mid   bn
	conv2 conv
}

// Model holds only the layers the ownership head needs: the trunk and the
// first value-head conv. The policy head and value MLP are dropped.
type Model struct {
	Name   string
	conv1  conv
	ginput matmul
	blocks []block
	tip    bn
	v1     conv
	v1bn   bn
	own    conv
}

const (
	numSpatial = 22
	numGlobal  = 19
)

// ---------------------------------------------------------------------------
// KataGo text model format (.txt / .txt.gz)

type tokenizer struct {
	r   *bufio.Reader
	err error
}

func (t *tokenizer) next() string {
	if t.err != nil {
		return ""
	}
	var buf []byte
	for {
		c, err := t.r.ReadByte()
		if err != nil {
			if len(buf) > 0 {
				return string(buf)
			}
			t.err = err
			return ""
		}
		if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
			if len(buf) > 0 {
				return string(buf)
			}
			continue
		}
		buf = append(buf, c)
	}
}

func (t *tokenizer) int() int {
	s := t.next()
	v, err := strconv.Atoi(s)
	if err != nil && t.err == nil {
		t.err = fmt.Errorf("expected int, got %q", s)
	}
	return v
}

func (t *tokenizer) floats(n int) []float32 {
	out := make([]float32, n)
	for i := range out {
		s := t.next()
		v, err := strconv.ParseFloat(s, 32)
		if err != nil && t.err == nil {
			t.err = fmt.Errorf("expected float, got %q", s)
		}
		out[i] = float32(v)
	}
	return out
}

func (t *tokenizer) conv() conv {
	t.next() // name
	ky, kx, in, out := t.int(), t.int(), t.int(), t.int()
	t.int() // dilation y
	t.int() // dilation x
	if ky != kx && t.err == nil {
		t.err = errors.New("non-square conv")
	}
	raw := t.floats(ky * kx * in * out) // file order: y, x, ic, oc
	c := conv{k: ky, in: in, out: out, w: make([]float32, len(raw))}
	i := 0
	for y := 0; y < ky; y++ {
		for x := 0; x < kx; x++ {
			for ic := 0; ic < in; ic++ {
				for oc := 0; oc < out; oc++ {
					c.w[((oc*ky+y)*kx+x)*in+ic] = raw[i]
					i++
				}
			}
		}
	}
	return c
}

func (t *tokenizer) bn() bn {
	t.next() // name
	n := t.int()
	eps, _ := strconv.ParseFloat(t.next(), 64)
	hasScale, hasBias := t.int() == 1, t.int() == 1
	mean, variance := t.floats(n), t.floats(n)
	scale := make([]float32, n)
	bias := make([]float32, n)
	for i := range scale {
		scale[i] = 1
	}
	if hasScale {
		scale = t.floats(n)
	}
	if hasBias {
		bias = t.floats(n)
	}
	// Same merge as KataGo's BatchNormLayerDesc::computeMerged.
	b := bn{scale: make([]float32, n), bias: make([]float32, n)}
	for i := 0; i < n; i++ {
		s := scale[i] / float32(math.Sqrt(float64(variance[i]+float32(eps))))
		b.scale[i] = s
		b.bias[i] = bias[i] - float32(s*mean[i])
	}
	return b
}

func (t *tokenizer) matmul() matmul {
	t.next() // name
	in, out := t.int(), t.int()
	raw := t.floats(in * out) // file order: ic, oc
	m := matmul{in: in, out: out, w: make([]float32, len(raw))}
	for ic := 0; ic < in; ic++ {
		for oc := 0; oc < out; oc++ {
			m.w[oc*in+ic] = raw[ic*out+oc]
		}
	}
	return m
}

func (t *tokenizer) matbias() {
	t.next()
	t.floats(t.int())
}

// ParseText reads a KataGo model in text format (decompressed). Only model
// version 8 is supported.
func ParseText(r io.Reader) (*Model, error) {
	t := &tokenizer{r: bufio.NewReaderSize(r, 1<<16)}
	m := &Model{Name: t.next()}
	if v := t.int(); v != 8 {
		return nil, fmt.Errorf("unsupported model version %d (want 8)", v)
	}
	if t.int() != numSpatial || t.int() != numGlobal {
		return nil, errors.New("unexpected input channel counts")
	}
	t.next() // trunk
	numBlocks := t.int()
	for i := 0; i < 5; i++ {
		t.int() // trunk, mid, regular, dilated, gpool channel counts
	}
	m.conv1 = t.conv()
	m.ginput = t.matmul()
	for i := 0; i < numBlocks && t.err == nil; i++ {
		kind := t.next()
		t.next() // block name
		var b block
		switch kind {
		case "ordinary_block":
			b.pre = t.bn()
			t.next() // activation
			b.conv1 = t.conv()
			b.mid = t.bn()
			t.next()
			b.conv2 = t.conv()
		case "gpool_block":
			b.gpool = true
			b.pre = t.bn()
			t.next()
			b.conv1 = t.conv()
			b.gconv = t.conv()
			b.gbn = t.bn()
			t.next()
			b.gmul = t.matmul()
			b.mid = t.bn()
			t.next()
			b.conv2 = t.conv()
		default:
			return nil, fmt.Errorf("unsupported block kind %q", kind)
		}
		m.blocks = append(m.blocks, b)
	}
	m.tip = t.bn()
	t.next() // trunk activation

	// Policy head (skipped).
	t.next()
	t.conv()
	t.conv()
	t.bn()
	t.next()
	t.matmul()
	t.bn()
	t.next()
	t.conv()
	t.matmul()

	// Value head: keep v1 and the ownership conv.
	t.next()
	m.v1 = t.conv()
	m.v1bn = t.bn()
	t.next()
	t.matmul() // v2
	t.matbias()
	t.next()
	t.matmul() // v3
	t.matbias()
	t.matmul() // sv3
	t.matbias()
	m.own = t.conv()
	if t.err != nil && t.err != io.EOF {
		return nil, t.err
	}
	if len(m.own.w) == 0 {
		return nil, errors.New("truncated model")
	}
	return m, nil
}

// ---------------------------------------------------------------------------
// Compact binary format: header, then every tensor in a fixed order. Conv and
// matmul weights are float16 (half the download), batch norms float32.

const magic = "GZOWN1\n"

// WriteBinary writes m in the compact format.
func (m *Model) WriteBinary(w io.Writer) error {
	bw := bufio.NewWriter(w)
	bw.WriteString(magic)
	put := func(v uint32) { binary.Write(bw, binary.LittleEndian, v) }
	put(uint32(len(m.Name)))
	bw.WriteString(m.Name)
	put(uint32(len(m.blocks)))
	half := func(xs []float32) {
		for _, x := range xs {
			binary.Write(bw, binary.LittleEndian, toHalf(x))
		}
	}
	full := func(xs []float32) { binary.Write(bw, binary.LittleEndian, xs) }
	wconv := func(c conv) { put(uint32(c.k)); put(uint32(c.in)); put(uint32(c.out)); half(c.w) }
	wmat := func(mm matmul) { put(uint32(mm.in)); put(uint32(mm.out)); half(mm.w) }
	wbn := func(b bn) { put(uint32(len(b.scale))); full(b.scale); full(b.bias) }

	wconv(m.conv1)
	wmat(m.ginput)
	for _, b := range m.blocks {
		if b.gpool {
			put(1)
		} else {
			put(0)
		}
		wbn(b.pre)
		wconv(b.conv1)
		if b.gpool {
			wconv(b.gconv)
			wbn(b.gbn)
			wmat(b.gmul)
		}
		wbn(b.mid)
		wconv(b.conv2)
	}
	wbn(m.tip)
	wconv(m.v1)
	wbn(m.v1bn)
	wconv(m.own)
	return bw.Flush()
}

// RoundToHalf replaces every conv/matmul weight by its float16 value, so the
// in-memory model computes exactly what a model read back from the binary
// format computes.
func (m *Model) RoundToHalf() {
	r := func(xs []float32) {
		for i, x := range xs {
			xs[i] = fromHalf(toHalf(x))
		}
	}
	r(m.conv1.w)
	r(m.ginput.w)
	for _, b := range m.blocks {
		r(b.conv1.w)
		r(b.gconv.w)
		r(b.gmul.w)
		r(b.conv2.w)
	}
	r(m.v1.w)
	r(m.own.w)
}

// ReadBinary reads a model written by WriteBinary.
func ReadBinary(r io.Reader) (*Model, error) {
	br := bufio.NewReaderSize(r, 1<<16)
	hdr := make([]byte, len(magic))
	if _, err := io.ReadFull(br, hdr); err != nil || string(hdr) != magic {
		return nil, errors.New("not a GonzaGo ownership model")
	}
	var err error
	get := func() int {
		var v uint32
		if err == nil {
			err = binary.Read(br, binary.LittleEndian, &v)
		}
		if v > 1<<20 && err == nil {
			err = errors.New("corrupt model header")
		}
		return int(v)
	}
	half := func(n int) []float32 {
		raw := make([]uint16, n)
		if err == nil {
			err = binary.Read(br, binary.LittleEndian, raw)
		}
		out := make([]float32, n)
		for i, h := range raw {
			out[i] = fromHalf(h)
		}
		return out
	}
	full := func(n int) []float32 {
		out := make([]float32, n)
		if err == nil {
			err = binary.Read(br, binary.LittleEndian, out)
		}
		return out
	}
	rconv := func() conv {
		c := conv{k: get(), in: get(), out: get()}
		c.w = half(c.k * c.k * c.in * c.out)
		return c
	}
	rmat := func() matmul {
		mm := matmul{in: get(), out: get()}
		mm.w = half(mm.in * mm.out)
		return mm
	}
	rbn := func() bn {
		n := get()
		return bn{scale: full(n), bias: full(n)}
	}

	m := &Model{}
	name := make([]byte, get())
	if err == nil {
		_, err = io.ReadFull(br, name)
	}
	m.Name = string(name)
	numBlocks := get()
	m.conv1 = rconv()
	m.ginput = rmat()
	for i := 0; i < numBlocks && err == nil; i++ {
		b := block{gpool: get() == 1}
		b.pre = rbn()
		b.conv1 = rconv()
		if b.gpool {
			b.gconv = rconv()
			b.gbn = rbn()
			b.gmul = rmat()
		}
		b.mid = rbn()
		b.conv2 = rconv()
		m.blocks = append(m.blocks, b)
	}
	m.tip = rbn()
	m.v1 = rconv()
	m.v1bn = rbn()
	m.own = rconv()
	if err != nil {
		return nil, fmt.Errorf("reading model: %w", err)
	}
	if m.conv1.in != numSpatial || m.ginput.in != numGlobal || m.own.out != 1 {
		return nil, errors.New("unexpected model shape")
	}
	return m, nil
}

// toHalf converts to IEEE 754 binary16, rounding to nearest even.
func toHalf(f float32) uint16 {
	b := math.Float32bits(f)
	sign := uint16(b>>16) & 0x8000
	exp := int((b>>23)&0xff) - 127 + 15
	mant := b & 0x7fffff
	switch {
	case exp >= 31:
		return sign | 0x7c00 // overflow -> inf (weights never get here)
	case exp <= 0:
		if exp < -10 {
			return sign
		}
		mant |= 0x800000
		shift := uint(14 - exp)
		h := mant >> shift
		rem := mant & (1<<shift - 1)
		half := uint32(1) << (shift - 1)
		if rem > half || (rem == half && h&1 == 1) {
			h++
		}
		return sign | uint16(h)
	}
	h := uint32(exp)<<10 | mant>>13
	rem := mant & 0x1fff
	if rem > 0x1000 || (rem == 0x1000 && h&1 == 1) {
		h++
	}
	return sign | uint16(h)
}

func fromHalf(h uint16) float32 {
	sign := uint32(h&0x8000) << 16
	exp := uint32(h>>10) & 0x1f
	mant := uint32(h & 0x3ff)
	switch {
	case exp == 0:
		if mant == 0 {
			return math.Float32frombits(sign)
		}
		// Subnormal: normalise.
		e := uint32(127 - 15 + 1)
		for mant&0x400 == 0 {
			mant <<= 1
			e--
		}
		return math.Float32frombits(sign | e<<23 | (mant&0x3ff)<<13)
	case exp == 31:
		return math.Float32frombits(sign | 0x7f800000 | mant<<13)
	}
	return math.Float32frombits(sign | (exp+127-15)<<23 | mant<<13)
}
