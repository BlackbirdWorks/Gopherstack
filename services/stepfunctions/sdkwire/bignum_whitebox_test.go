package sdkwire

import (
	"math"
	"math/big"
	"strconv"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type bigCapture struct {
	smithy.ShapeSerializer
	smithy.ShapeDeserializer

	dec *smithy.BigDecimal
	num *big.Int
}

func (c *bigCapture) WriteBigDecimal(_ *smithy.Schema, v *smithy.BigDecimal) { c.dec = v }
func (c *bigCapture) WriteBigInt(_ *smithy.Schema, v *big.Int)               { c.num = v }

func (c *bigCapture) ReadBigDecimal(_ *smithy.Schema, v **smithy.BigDecimal) error {
	*v = c.dec

	return nil
}

func (c *bigCapture) ReadBigInt(_ *smithy.Schema, v **big.Int) error {
	*v = c.num

	return nil
}

func bigSchema(typ smithy.ShapeType) *smithy.Schema {
	return smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Big"}, typ, 0)
}

func TestFloatToBigDecimal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mant string
		f    float64
		exp  int64
	}{
		{name: "zero", mant: "0", f: 0, exp: 0},
		{name: "positive", mant: "42", f: 42, exp: 0},
		{name: "negative", mant: "-7", f: -7, exp: 0},
		{name: "tenth", mant: "1", f: 0.1, exp: -1},
		{name: "neg fraction", mant: "-15", f: -1.5, exp: -1},
		{name: "fraction", mant: "123456", f: 123.456, exp: -3},
		{name: "tiny", mant: "1", f: 1e-7, exp: -7},
		{name: "large", mant: "1000000000000000000000", f: 1e21, exp: 0},
		{name: "huge", mant: "1" + zeros(300), f: 1e300, exp: 0},
		{name: "max", mant: "", f: math.MaxFloat64, exp: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := floatToBigDecimal(tt.f)
			require.NotNil(t, got.Mantissa)

			if tt.mant != "" {
				assert.Equal(t, tt.mant, got.Mantissa.String())
				assert.Equal(t, tt.exp, got.Exp)
			}

			back, err := strconv.ParseFloat(got.Mantissa.String()+"e"+strconv.FormatInt(got.Exp, 10), 64)
			require.NoError(t, err)
			assert.InDelta(t, tt.f, back, 0)
		})
	}
}

func zeros(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = '0'
	}

	return string(b)
}

func TestBigNumberRoundTrip(t *testing.T) {
	t.Parallel()

	values := []float64{
		0, 1, -1, 42, -7, 0.1, -1.5, 123.456, 1e-7, -1e-7, 1e21, -1e21, 1e300,
		math.MaxFloat64, -math.MaxFloat64,
	}

	for _, typ := range []smithy.ShapeType{smithy.ShapeTypeBigDecimal, smithy.ShapeTypeBigInteger} {
		for _, f := range values {
			if typ == smithy.ShapeTypeBigInteger && math.Trunc(f) != f {
				continue
			}

			t.Run(strconv.FormatFloat(f, 'g', -1, 64), func(t *testing.T) {
				t.Parallel()

				c := &bigCapture{}
				sch := bigSchema(typ)
				in := &input{}

				require.NoError(t, in.writeNumber(c, sch, f))

				got, ok, err := readNumber(c, sch)
				require.NoError(t, err)
				assert.True(t, ok)
				assert.InDelta(t, f, got, 0)
			})
		}
	}
}

func TestBigNumberNonFinite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		v    any
		name string
	}{
		{v: math.NaN(), name: "nan"},
		{v: math.Inf(1), name: "inf"},
		{v: math.Inf(-1), name: "neg inf"},
		{v: "NaN", name: "nan string"},
		{v: "Inf", name: "inf string"},
	}

	for _, typ := range []smithy.ShapeType{smithy.ShapeTypeBigDecimal, smithy.ShapeTypeBigInteger} {
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()

				c := &bigCapture{}
				err := (&input{}).writeNumber(c, bigSchema(typ), tt.v)
				require.ErrorIs(t, err, ErrBadValue)
				assert.Nil(t, c.dec)
				assert.Nil(t, c.num)
			})
		}
	}
}

func TestReadBigDecimalParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		mant    int64
		exp     int64
		want    float64
		wantErr bool
	}{
		{name: "negative mantissa", mant: -15, exp: -1, want: -1.5},
		{name: "big exponent", mant: 1, exp: 308, want: 1e308},
		{name: "small exponent", mant: 1, exp: -320, want: 1e-320},
		{name: "underflow", mant: 1, exp: -400, want: 0},
		{name: "overflow", mant: 1, exp: 400, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := &bigCapture{dec: &smithy.BigDecimal{Mantissa: big.NewInt(tt.mant), Exp: tt.exp}}
			got, _, err := readNumber(c, bigSchema(smithy.ShapeTypeBigDecimal))

			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			assert.InDelta(t, tt.want, got, 0)
		})
	}
}
