package memorypack_test

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"

	"github.com/arisu-archive/memorypack-go/v2"
	"github.com/arisu-archive/memorypack-go/v2/internal/interopmodel"
)

var (
	benchBytesSink      []byte
	benchScalarGenSink  interopmodel.ScalarRecord
	benchScalarReflSink interopmodel.ReflectionScalarRecord
	benchMixedGenSink   interopmodel.MixedRecord
	benchMixedReflSink  interopmodel.ReflectionMixedRecord
	benchOrderGenSink   interopmodel.Order
	benchOrderReflSink  interopmodel.ReflectionOrder
)

func BenchmarkCodegen(b *testing.B) {
	scalarGen, scalarRefl := makeBenchScalarInputs()
	verifyBenchPairParity(b, scalarGen, scalarRefl)

	mixedGen, mixedRefl := makeBenchMixedInputs(b)
	verifyBenchPairParity(b, mixedGen, mixedRefl)

	orderGen, orderRefl := makeBenchOrderInputs(b)
	verifyBenchPairParity(b, orderGen, orderRefl)

	b.Run("Scalar", func(b *testing.B) {
		b.Run("Reflection", func(b *testing.B) {
			benchRoundTrip(b, scalarRefl, func(in, out interopmodel.ReflectionScalarRecord) bool {
				return out.F == in.F && out.L == in.L
			}, &benchScalarReflSink)
		})
		b.Run("Generated", func(b *testing.B) {
			benchRoundTrip(b, scalarGen, func(in, out interopmodel.ScalarRecord) bool {
				return out.F == in.F && out.L == in.L
			}, &benchScalarGenSink)
		})
	})
	b.Run("Mixed", func(b *testing.B) {
		b.Run("Reflection", func(b *testing.B) {
			benchRoundTrip(b, mixedRefl, func(in, out interopmodel.ReflectionMixedRecord) bool {
				return out.Tail == in.Tail && out.Name == in.Name
			}, &benchMixedReflSink)
		})
		b.Run("Generated", func(b *testing.B) {
			benchRoundTrip(b, mixedGen, func(in, out interopmodel.MixedRecord) bool {
				return out.Tail == in.Tail && out.Name == in.Name
			}, &benchMixedGenSink)
		})
	})
	b.Run("Order", func(b *testing.B) {
		b.Run("Reflection", func(b *testing.B) {
			benchRoundTrip(b, orderRefl, func(in, out interopmodel.ReflectionOrder) bool {
				return out.Tail == in.Tail && out.ID == in.ID
			}, &benchOrderReflSink)
		})
		b.Run("Generated", func(b *testing.B) {
			benchRoundTrip(b, orderGen, func(in, out interopmodel.Order) bool {
				return out.Tail == in.Tail && out.ID == in.ID
			}, &benchOrderGenSink)
		})
	})
}

func benchRoundTrip[T any](b *testing.B, inputs []T, match func(in, out T) bool, sink *T) {
	b.Helper()
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		in := inputs[i%len(inputs)]
		data, err := memorypack.Serialize(&in)
		if err != nil {
			b.Fatal(err)
		}
		var out T
		if err = memorypack.Deserialize(data, &out); err != nil {
			b.Fatal(err)
		}
		if !match(in, out) {
			b.Fatalf("unexpected decoded value: got %+v, want %+v", out, in)
		}
		benchBytesSink = data
		*sink = out
	}
}

func verifyBenchPairParity[G, R any](b *testing.B, genInputs []G, reflInputs []R) {
	b.Helper()
	if len(genInputs) != len(reflInputs) {
		b.Fatalf("mismatched benchmark input counts: %d vs %d", len(genInputs), len(reflInputs))
	}
	for i := range genInputs {
		genBytes, err := memorypack.Serialize(&genInputs[i])
		if err != nil {
			b.Fatalf("parity gen serialize[%d]: %v", i, err)
		}
		reflBytes, err := memorypack.Serialize(&reflInputs[i])
		if err != nil {
			b.Fatalf("parity refl serialize[%d]: %v", i, err)
		}
		if !bytes.Equal(genBytes, reflBytes) {
			b.Fatalf("parity bytes[%d] mismatch:\n gen=%X\nrefl=%X", i, genBytes, reflBytes)
		}
		var outGen G
		if err = decodeExact(genBytes, &outGen); err != nil || !reflect.DeepEqual(outGen, genInputs[i]) {
			b.Fatalf("parity gen decode[%d]: err=%v", i, err)
		}
		var outRefl R
		if err = decodeExact(reflBytes, &outRefl); err != nil || !reflect.DeepEqual(outRefl, reflInputs[i]) {
			b.Fatalf("parity refl decode[%d]: err=%v", i, err)
		}
	}
}

func makeBenchScalarInputs() ([]interopmodel.ScalarRecord, []interopmodel.ReflectionScalarRecord) {
	const count = 8
	gen := make([]interopmodel.ScalarRecord, count)
	refl := make([]interopmodel.ReflectionScalarRecord, count)
	for i := range count {
		s := interopmodel.ScalarRecord{
			A: i%2 == 0,
			B: int8(-100 + i*13),
			C: uint8(i * 31),
			D: int16(-10000 + i*1234),
			E: uint16(5000 + i*4321),
			F: int32(-500000 + i*100003),
			G: uint32(1000000 + i*200003),
			H: int64(-9000000000) + int64(i)*123456789,
			I: uint64(9000000000) + uint64(i)*987654321,
			J: float64(i)*12.375 - 45.5,
			K: -123456 + i*7777,
			L: uint(123456 + i*8888),
		}
		gen[i] = s
		refl[i] = interopmodel.ReflectionScalarRecord(s)
	}
	return gen, refl
}

func makeBenchMixedInputs(b *testing.B) ([]interopmodel.MixedRecord, []interopmodel.ReflectionMixedRecord) {
	b.Helper()
	const count = 8
	baseGuid, err := memorypack.ParseGuid("00112233-4455-6677-8899-aabbccddeeff")
	if err != nil {
		b.Fatal(err)
	}
	gen := make([]interopmodel.MixedRecord, count)
	refl := make([]interopmodel.ReflectionMixedRecord, count)
	for i := range count {
		g := baseGuid
		g.A += uint32(i)
		name := fmt.Sprintf("mixed-record-%02d-界", i)
		var note *string
		if i%2 == 0 {
			s := fmt.Sprintf("note-%d", i)
			note = &s
		}
		tags := []int32{int32(i), int32(i * 10), int32(-i * 7), int32(i + 42)}
		gen[i] = interopmodel.MixedRecord{
			Base:      interopmodel.Base{ID: int32(100 + i)},
			Active:    i%2 == 0,
			Count:     int32(i*17 - 50),
			Score:     float64(i)*1.75 + 0.25,
			Name:      name,
			Note:      note,
			Tags:      tags,
			RequestID: g,
			Tail:      uint32(0x1000 + i),
		}
		refl[i] = interopmodel.ReflectionMixedRecord{
			ReflectionBase: interopmodel.ReflectionBase{ID: int32(100 + i)},
			Active:         i%2 == 0,
			Count:          int32(i*17 - 50),
			Score:          float64(i)*1.75 + 0.25,
			Name:           name,
			Note:           note,
			Tags:           append([]int32(nil), tags...),
			RequestID:      g,
			Tail:           uint32(0x1000 + i),
		}
	}
	return gen, refl
}

func makeBenchOrderInputs(b *testing.B) ([]interopmodel.Order, []interopmodel.ReflectionOrder) {
	b.Helper()
	const count = 8
	g1, err := memorypack.ParseGuid("00112233-4455-6677-8899-aabbccddeeff")
	if err != nil {
		b.Fatal(err)
	}
	g2, err := memorypack.ParseGuid("fedcba98-7654-3210-0123-456789abcdef")
	if err != nil {
		b.Fatal(err)
	}
	const signBit int32 = -1 << 31
	decNeg, err := memorypack.DecimalFromBits([4]int32{0x11223344, 0x55667788, 0x09ABCDEF, signBit | (5 << 16)})
	if err != nil {
		b.Fatal(err)
	}
	decNegZero, err := memorypack.DecimalFromBits([4]int32{0, 0, 0, signBit | (2 << 16)})
	if err != nil {
		b.Fatal(err)
	}

	gen := make([]interopmodel.Order, count)
	refl := make([]interopmodel.ReflectionOrder, count)
	for i := range count {
		reqID := g1
		reqID.A += uint32(i)
		dt, dtErr := memorypack.NewDateTime(sampleDateTimeTicks+int64(i)*1000, memorypack.DateTimeKindUTC)
		if dtErr != nil {
			b.Fatal(dtErr)
		}
		net10, net10Err := memorypack.NewNet10DateTimeOffset(sampleUTCTicksNeg300+int64(i)*1000, -300)
		if net10Err != nil {
			b.Fatal(net10Err)
		}
		unity, unityErr := memorypack.NewUnityDateTimeOffset(sampleUTCTicksNeg300+int64(i)*1000, -300)
		if unityErr != nil {
			b.Fatal(unityErr)
		}
		var optGuid *memorypack.Guid
		var optCount *int32
		var note *string
		var safeGuid memorypack.SafeNullable[memorypack.Guid]
		if i%2 == 0 {
			og := g2
			og.A += uint32(i)
			optGuid = &og
			oc := int32(-77 + i)
			optCount = &oc
			s := fmt.Sprintf("order-%02d-界", i)
			note = &s
			safeGuid = memorypack.SafeNullable[memorypack.Guid]{Value: reqID, HasValue: true}
		}
		var safeAmount memorypack.SafeNullable[memorypack.Decimal]
		if i%3 != 0 {
			safeAmount = memorypack.SafeNullable[memorypack.Decimal]{Value: decNegZero, HasValue: true}
		}

		gen[i] = interopmodel.Order{
			Base:          interopmodel.Base{ID: int32(101 + i)},
			RequestID:     reqID,
			Amount:        decNeg,
			CreatedAt:     dt,
			Duration:      memorypack.TimeSpan(-123456789012345 + int64(i)*77),
			ScheduledAt:   net10,
			LegacyAt:      unity,
			OptionalGuid:  optGuid,
			NullGuid:      nil,
			SafeGuid:      safeGuid,
			SafeGuidNull:  memorypack.SafeNullable[memorypack.Guid]{},
			SafeAmount:    safeAmount,
			OptionalCount: optCount,
			Note:          note,
			Tail:          uint32(0xCAFE0000) + uint32(i),
		}
		refl[i] = interopmodel.ReflectionOrder{
			ReflectionBase: interopmodel.ReflectionBase{ID: int32(101 + i)},
			RequestID:      reqID,
			Amount:         decNeg,
			CreatedAt:      dt,
			Duration:       memorypack.TimeSpan(-123456789012345 + int64(i)*77),
			ScheduledAt:    net10,
			LegacyAt:       unity,
			OptionalGuid:   optGuid,
			NullGuid:       nil,
			SafeGuid:       safeGuid,
			SafeGuidNull:   memorypack.SafeNullable[memorypack.Guid]{},
			SafeAmount:     safeAmount,
			OptionalCount:  optCount,
			Note:           note,
			Tail:           uint32(0xCAFE0000) + uint32(i),
		}
	}
	return gen, refl
}
