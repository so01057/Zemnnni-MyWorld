package jv

import (
	"encoding/json"
	"math"
	"testing"
)

// The expected strings below were printed by Java 21 (Double.toString, BigDecimal, String.format)
// on the same inputs; see the javafix program described in the package docs of the PR.

func TestDoubleMatchesJava(t *testing.T) {
	cases := []struct {
		bits int64
		java string
	}{
		{0, "0.0"}, {-9223372036854775808, "-0.0"}, {4607182418800017408, "1.0"}, {4636737291354636288, "100.0"},
		{4653786318654930944, "1380.5"}, {4591870180066957722, "0.1"}, {4562254508917369340, "0.001"},
		{4561440258104740754, "9.0E-4"}, {4711630319722168320, "1.0E7"}, {4711630319185297408, "9999999.0"},
		{4712889646492470477, "1.23456789E7"}, {4532020583610935537, "1.0E-5"}, {4638387860618067575, "123.456"},
		{4921056587992461136, "1.0E21"}, {4463399334375249557, "2.5E-10"}, {4679546776582094848, "70000.0"},
		{4594629985918610362, "0.1516"}, {4763665526503243776, "3.0E10"}, {4640787716269502628, "187.12"},
		{9218868437227405311, "1.7976931348623157E308"}, {1, "4.9E-324"}, {4599075939470750515, "0.3"},
		{4604180019048437077, "0.6666666666666666"}, {4599676419421066581, "0.3333333333333333"},
		{4636745978853839293, "100.12345678901234"}, {4616583683022153318, "4.35"}, {4696837146684686336, "1000000.0"},
	}
	for _, c := range cases {
		f := math.Float64frombits(uint64(c.bits))
		if got := Double(f); got != c.java {
			t.Errorf("Double(%v) = %q, Java %q", f, got, c.java)
		}
	}
}

func TestBigDecimalValueOfDoubleMatchesJava(t *testing.T) {
	cases := map[int64]string{
		-9223372036854775808: "0.0", 4561440258104740754: "0.00090", 4711630319722168320: "1.0E+7",
		4532020583610935537: "0.000010", 4921056587992461136: "1.0E+21", 4463399334375249557: "2.5E-10",
		4763665526503243776: "3.0E+10", 9218868437227405311: "1.7976931348623157E+308", 1: "4.9E-324",
		4712889646492470477: "12345678.9", 4636737291354636288: "100.0",
	}
	for bits, java := range cases {
		d, err := FromDouble(math.Float64frombits(uint64(bits)))
		if err != nil || d.String() != java {
			t.Errorf("valueOf(%v) = %q (%v), Java %q", math.Float64frombits(uint64(bits)), d.String(), err, java)
		}
	}
}

func TestParseAndToStringMatchJava(t *testing.T) {
	cases := []struct {
		in, str, plain string
		scale          int32
	}{
		{"0", "0", "0", 0}, {"1.0E+7", "1.0E+7", "10000000", -6}, {"1E+3", "1E+3", "1000", -3},
		{"-0.00", "0.00", "0.00", 2}, {"1234.5600", "1234.5600", "1234.5600", 4}, {"0.000001", "0.000001", "0.000001", 6},
		{"0.0000001", "1E-7", "0.0000001", 7}, {"123E-10", "1.23E-8", "0.0000000123", 10},
		{"-1.5E-7", "-1.5E-7", "-0.00000015", 8}, {"+12.30", "12.30", "12.30", 2}, {"1e2", "1E+2", "100", -2},
		{"00012", "12", "12", 0}, {"-0", "0", "0", 0}, {".5", "0.5", "0.5", 1}, {"5.", "5", "5", 0},
	}
	for _, c := range cases {
		d, err := Parse(c.in)
		if err != nil || d.String() != c.str || d.PlainString() != c.plain || d.Scale() != c.scale {
			t.Errorf("Parse(%q) = %q %q scale %d (%v), Java %q %q %d", c.in, d.String(), d.PlainString(), d.Scale(), err, c.str, c.plain, c.scale)
		}
	}
	for _, bad := range []string{"", "-", ".", "1e", "abc", "1,000", "1.2.3", "e5", " 1"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) must fail like new BigDecimal", bad)
		}
	}
}

func TestArithmeticMatchesJava(t *testing.T) {
	/* x, y, add, sub, mul, div2, div6, mul.setScale0, x*100/y (2), x/y(6)*100 */
	cases := [][10]string{
		{"1333.33", "300", "1633.33", "1033.33", "399999.00", "4.44", "4.444433", "399999", "444.44", "444.443300"},
		{"600000", "1000000", "1600000", "-400000", "600000000000", "0.60", "0.600000", "600000000000", "60.00", "60.000000"},
		{"-100000", "500000", "400000", "-600000", "-50000000000", "-0.20", "-0.200000", "-50000000000", "-20.00", "-20.000000"},
		{"0.1516", "100", "100.1516", "-99.8484", "15.1600", "0.00", "0.001516", "15", "0.15", "0.151600"},
		{"1.005", "3", "4.005", "-1.995", "3.015", "0.34", "0.335000", "3", "33.50", "33.500000"},
		{"2", "3", "5", "-1", "6", "0.67", "0.666667", "6", "66.67", "66.666700"},
		{"-2", "3", "1", "-5", "-6", "-0.67", "-0.666667", "-6", "-66.67", "-66.666700"},
		{"-1", "8", "7", "-9", "-8", "-0.13", "-0.125000", "-8", "-12.50", "-12.500000"},
		{"125", "1000", "1125", "-875", "125000", "0.13", "0.125000", "125000", "12.50", "12.500000"},
		{"1E+3", "7", "1007", "993", "7E+3", "142.86", "142.857143", "7000", "14285.71", "14285.714300"},
	}
	for _, c := range cases {
		x, _ := Parse(c[0])
		y, _ := Parse(c[1])
		got := [10]string{c[0], c[1], x.Add(y).String(), x.Sub(y).String(), x.Mul(y).String(),
			x.MustDiv(y, 2).String(), x.MustDiv(y, 6).String(), x.Mul(y).SetScale(0).String(),
			x.Mul(Hundred).MustDiv(y, 2).String(), x.MustDiv(y, 6).Mul(Hundred).String()}
		if got != c {
			t.Errorf("ops on %s, %s:\n got  %v\n java %v", c[0], c[1], got, c)
		}
	}
	if _, err := FromInt(1).Div(Zero(), 2); err != ErrDivideByZero {
		t.Fatal("divide by zero must fail")
	}
	a, _ := Parse("2.0")
	b, _ := Parse("2.00")
	if a.Cmp(b) != 0 || a.Int64() != 2 {
		t.Fatal("compareTo is numeric")
	}
}

func TestFormatMatchesJava(t *testing.T) {
	/* bits, %,.0f, %.2f, %+.2f%%, $%.2f, %,.0f원 */
	cases := []struct {
		bits int64
		out  [5]string
	}{
		{0, [5]string{"0", "0.00", "+0.00%", "$0.00", "0원"}},
		{-9223372036854775808, [5]string{"-0", "-0.00", "-0.00%", "$-0.00", "-0원"}},
		{4602678819172646912, [5]string{"1", "0.50", "+0.50%", "$0.50", "1원"}},
		{4609434218613702656, [5]string{"2", "1.50", "+1.50%", "$1.50", "2원"}},
		{4612811918334230528, [5]string{"3", "2.50", "+2.50%", "$2.50", "3원"}},
		{-4620693217682128896, [5]string{"-1", "-0.50", "-0.50%", "$-0.50", "-1원"}},
		{4593671619917905920, [5]string{"0", "0.13", "+0.13%", "$0.13", "0원"}},
		{4607204936798154260, [5]string{"1", "1.01", "+1.01%", "$1.01", "1원"}},
		{4698053238757261312, [5]string{"1,234,568", "1234567.50", "+1234567.50%", "$1234567.50", "1,234,568원"}},
		{-4525318798097943993, [5]string{"-1,234,567", "-1234567.50", "-1234567.50%", "$-1234567.50", "-1,234,567원"}},
		{4636736939510915400, [5]string{"100", "100.00", "+100.00%", "$100.00", "100원"}},
		{4921056587992461136, [5]string{"1,000,000,000,000,000,000,000", "1000000000000000000000.00", "+1000000000000000000000.00%", "$1000000000000000000000.00", "1,000,000,000,000,000,000,000원"}},
		{4572413476755212572, [5]string{"0", "0.00", "+0.00%", "$0.00", "0원"}},
		{-4661117527937406468, [5]string{"-0", "-0.00", "-0.00%", "$-0.00", "-0원"}},
		{4623139235229744497, [5]string{"12", "12.35", "+12.35%", "$12.35", "12원"}},
		{4653786318654930944, [5]string{"1,381", "1380.50", "+1380.50%", "$1380.50", "1,381원"}},
		{4614256650576692846, [5]string{"3", "3.14", "+3.14%", "$3.14", "3원"}},
		{4711630319722168320, [5]string{"10,000,000", "10000000.00", "+10000000.00%", "$10000000.00", "10,000,000원"}},
	}
	for _, c := range cases {
		f := math.Float64frombits(uint64(c.bits))
		got := [5]string{Fixed(f, 0, true, false), Fixed(f, 2, false, false), Fixed(f, 2, false, true) + "%",
			"$" + Fixed(f, 2, false, false), Fixed(f, 0, true, false) + "원"}
		if got != c.out {
			t.Errorf("format(%v):\n got  %v\n java %v", f, got, c.out)
		}
	}
}

func TestExternalValues(t *testing.T) {
	/* Mirrors ExternalValuesTest on the Java side, plus Jackson's Map number types. */
	if Text(nil) != "" || Text("  a b \n") != "a b" || Text(json.Number("1380.50")) != "1380.5" || Text(json.Number("12")) != "12" {
		t.Fatal("text")
	}
	if ToLong("1,234") != 1234 || ToLong("") != 0 || ToLong("x") != 0 || ToLong(json.Number("2.0")) != 0 || ToLong("+7") != 7 {
		t.Fatal("toLong")
	}
	if ToDecimal("1,234.50").String() != "1234.50" || !ToDecimal("abc").IsZero() || ToDecimal(json.Number("100")).String() != "100" ||
		ToDecimal(json.Number("100.0")).String() != "100.0" {
		t.Fatal("toBigDecimal")
	}
}

func TestTrimBlankCap(t *testing.T) {
	if !IsBlank(" \t\u2003") || IsBlank("\u00A0") || Trim("\u00A0x\u0001") != "\u00A0x" {
		t.Fatal("Java isBlank/trim")
	}
	if Cap("가나다라", 2) != "가나" || Cap("abc", 5) != "abc" || Cap("a😀b", 2) != "a" {
		t.Fatal("cap counts UTF-16 units")
	}
}

func TestEncoders(t *testing.T) {
	if got := URLEncode("https://x.dev/a b~*"); got != "https%3A%2F%2Fx.dev%2Fa+b%7E*" {
		t.Fatalf("URLEncoder = %s", got)
	}
	if got := Query("before", "2026-01-02T09:00:00+09:00", "q", "a b&c"); got != "before=2026-01-02T09:00:00+09:00&q=a%20b%26c" {
		t.Fatalf("query = %s", got)
	}
}

func TestBodyLeniency(t *testing.T) {
	b, err := ReadBody([]byte(`{"quantity":"5","price":70000.50,"active":"true","label":12,"x":{"y":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	q, _ := b.Long("quantity")
	p, _ := b.Decimal("price")
	a, _ := b.Bool("active")
	l, _ := b.Str("label")
	if q != 5 || p.String() != "70000.50" || !a || *l != "12" {
		t.Fatalf("coercion: %d %v %v %v", q, p, a, *l)
	}
	if _, err := b.Str("x"); err != ErrBody {
		t.Fatal("object into String must fail")
	}
	for _, bad := range []string{``, `null`, `[]`, `{`} {
		if _, err := ReadBody([]byte(bad)); err != ErrBody {
			t.Fatalf("%q must be unreadable", bad)
		}
	}
}

func TestTrimmedDropsTheZerosAfterAFraction(t *testing.T) {
	for in, want := range map[string]string{"3": "3", "3.0": "3", "3.000": "3", "0.25": "0.25", "0.2500": "0.25", "100": "100",
		"1E+2": "100", "0": "0", "0.000": "0", "-1.50": "-1.5", "10.0100": "10.01", "1200.00": "1200"} {
		d, err := Parse(in)
		if err != nil {
			t.Fatal(err)
		}
		got := d.Trimmed()
		if got.String() != want || got.Cmp(d) != 0 {
			t.Errorf("Trimmed(%s) = %s, want %s", in, got, want)
		}
		if raw, _ := got.MarshalJSON(); string(raw) != want {
			t.Errorf("JSON of Trimmed(%s) = %s, want %s", in, raw, want)
		}
	}
}
