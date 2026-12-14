package java

import (
	"os/exec"
	"testing"

	"github.com/opencost/bingen/internal/types"
)

// hostileStructs builds one struct per length-prefixed wire shape, so each
// hostile payload is just a version byte followed by the field under test.
func hostileStructs() []types.GenType {
	stringT := types.BasicTypes[types.TypeString]
	opts := func() *types.GenerateTypeOpts {
		return &types.GenerateTypeOpts{SetName: "Hostile", SetVersion: 1, IsStreamable: true}
	}

	return []types.GenType{
		&types.StructType{
			BasicType: types.NewBasicType("", "ListHolder", types.TypeStruct, false, false),
			Fields: []*types.StructField{{Name: "List", Type: &types.SliceType{
				BasicType: types.NewBasicType("", "[]string", types.TypeSlice, false, false),
				InnerType: stringT,
			}}},
			Opts: opts(),
		},
		&types.StructType{
			BasicType: types.NewBasicType("", "MapHolder", types.TypeStruct, false, false),
			Fields: []*types.StructField{{Name: "ByKey", Type: &types.MapType{
				BasicType: types.NewBasicType("", "map[string]string", types.TypeMap, false, false),
				KeyType:   stringT,
				ValueType: stringT,
			}}},
			Opts: opts(),
		},
		&types.StructType{
			BasicType: types.NewBasicType("", "TimeHolder", types.TypeStruct, false, false),
			Fields: []*types.StructField{{Name: "At", Type: &types.ReferenceType{
				BasicType: types.NewBasicType("", "time.Time", types.TypeReference, false, false),
				Resolve:   func() types.GenType { return nil },
			}}},
			Opts: opts(),
		},
	}
}

// hostileHarness decodes payloads whose length prefixes claim far more data
// than they carry, or a negative amount. Each must fail with a decode error
// before allocating the claimed size: run under a small heap, an allocation
// sized from the wire surfaces as an OutOfMemoryError and fails the case.
const hostileHarness = `import com.opencost.hostile.ListHolderDecoder;
import com.opencost.hostile.ListHolderStreamer;
import com.opencost.hostile.MapHolderDecoder;
import com.opencost.hostile.MapHolderStreamer;
import com.opencost.hostile.TimeHolderDecoder;
import com.bingen.ReadBuffer;
import com.bingen.WriteBuffer;
import java.io.ByteArrayInputStream;
import java.nio.BufferUnderflowException;
import java.nio.charset.StandardCharsets;

public class HostileMain {
    interface Decode {
        void run() throws Exception;
    }

    static int failures = 0;

    static void expect(String name, Class<? extends Throwable> want, Decode decode) {
        try {
            decode.run();
            System.out.println("FAIL " + name + ": decoded without error");
            failures++;
        } catch (Throwable e) {
            if (want.isInstance(e)) {
                System.out.println("ok   " + name + ": " + e);
            } else {
                System.out.println("FAIL " + name + ": want " + want.getSimpleName() + ", got " + e);
                failures++;
            }
        }
    }

    // a version 1 payload whose single collection field is present with the given length
    static WriteBuffer collection(int length) {
        WriteBuffer wb = WriteBuffer.create();
        wb.writeUInt8(1); // version
        wb.writeUInt8(1); // present
        wb.writeInt(length);
        return wb;
    }

    static byte[] time(int length, byte[] blob) {
        WriteBuffer wb = WriteBuffer.create();
        wb.writeUInt8(1); // version
        wb.writeInt(length);
        wb.writeBytes(blob);
        return wb.bytes();
    }

    static byte[] stringTable(int count) {
        WriteBuffer wb = WriteBuffer.create();
        wb.writeBytes("BGST".getBytes(StandardCharsets.US_ASCII));
        wb.writeInt(count);
        return wb.bytes();
    }

    public static void main(String[] args) {
        final int huge = Integer.MAX_VALUE;

        expect("readBytes/bytes", BufferUnderflowException.class,
            () -> ReadBuffer.fromBytes(new byte[4]).readBytes(huge));
        expect("readBytes/stream", BufferUnderflowException.class,
            () -> ReadBuffer.fromStream(new ByteArrayInputStream(new byte[4])).readBytes(huge));

        expect("stringTable/huge", BufferUnderflowException.class,
            () -> ListHolderDecoder.fromBytes(stringTable(huge)));
        expect("stringTable/negative", IllegalStateException.class,
            () -> ListHolderDecoder.fromBytes(stringTable(-1)));

        expect("slice/huge", BufferUnderflowException.class,
            () -> ListHolderDecoder.fromBytes(collection(huge).bytes()));
        expect("slice/negative", IllegalStateException.class,
            () -> ListHolderDecoder.fromBytes(collection(-1).bytes()));

        // one real entry: a presized map allocates its table on the first put
        WriteBuffer oneEntry = collection(huge);
        oneEntry.writeString("k");
        oneEntry.writeString("v");
        expect("map/huge", BufferUnderflowException.class,
            () -> MapHolderDecoder.fromBytes(oneEntry.bytes()));
        expect("map/negative", IllegalStateException.class,
            () -> MapHolderDecoder.fromBytes(collection(-1).bytes()));

        // a streamer must reject a negative count, not stream zero elements
        expect("stream/slice-negative", IllegalStateException.class,
            () -> ListHolderStreamer.stream(collection(-1).bytes(), (fi, v) -> true));
        expect("stream/map-negative", IllegalStateException.class,
            () -> MapHolderStreamer.stream(collection(-1).bytes(), (fi, v) -> true));

        // go's time.MarshalBinary is exactly 15 (v1) or 16 (v2) bytes
        expect("time/huge", IllegalArgumentException.class,
            () -> TimeHolderDecoder.fromBytes(time(huge, new byte[0])));
        expect("time/negative", IllegalStateException.class,
            () -> TimeHolderDecoder.fromBytes(time(-1, new byte[0])));
        expect("time/short", IllegalArgumentException.class,
            () -> TimeHolderDecoder.fromBytes(time(1, new byte[] {1})));
        byte[] v2Short = new byte[15];
        v2Short[0] = 2;
        expect("time/v2-short", IllegalArgumentException.class,
            () -> TimeHolderDecoder.fromBytes(time(15, v2Short)));

        System.exit(failures == 0 ? 0 : 1);
    }
}
`

// TestDecode_HostileLengths proves that lengths read from the wire never size
// an allocation before the data they claim has actually arrived.
func TestDecode_HostileLengths(t *testing.T) {
	const goPackage = "hostile"
	const harnessName = "HostileMain"

	checkJava(t)

	out := buildJavaTestFromTypes(t, ".", goPackage, BaseJavaPackage,
		newTypesCollectionWith(hostileStructs()...),
		&javaSource{FileName: harnessName, Source: hostileHarness},
	)

	run := exec.Command(javaExec, "-Xmx32m", "-cp", "classes", harnessName)
	run.Dir = out

	o, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("%s failed: %v\n%s", harnessName, err, o)
	}
	t.Logf("%s", o)
}
