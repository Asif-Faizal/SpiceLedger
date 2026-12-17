import 'package:flutter_test/flutter_test.dart';
import 'package:spice_ledger/core/json/decimal_converter.dart';

void main() {
  group('parseDecimal', () {
    test('reads decimal strings as the backend sends them', () {
      expect(parseDecimal('0.10'), 0.1);
      expect(parseDecimal('100.2500'), 100.25);
      expect(parseDecimal('-42.5'), -42.5);
      expect(parseDecimal('0'), 0);
      expect(parseDecimal(' 7.00 '), 7);
    });

    test('still accepts JSON numbers', () {
      expect(parseDecimal(3), 3.0);
      expect(parseDecimal(3), isA<double>());
      expect(parseDecimal(2.75), 2.75);
    });

    test('rejects values that are not numbers', () {
      expect(() => parseDecimal('abc'), throwsFormatException);
      expect(() => parseDecimal(''), throwsFormatException);
      expect(() => parseDecimal(null), throwsFormatException);
      expect(() => parseDecimal(true), throwsFormatException);
    });
  });

  test('parseDecimalOrNull passes null through', () {
    expect(parseDecimalOrNull(null), isNull);
    expect(parseDecimalOrNull('1.50'), 1.5);
  });

  test('DecimalConverter round-trips through a string', () {
    const converter = DecimalConverter();
    expect(converter.fromJson('12.34'), 12.34);
    expect(converter.toJson(12.34), '12.34');
    expect(converter.fromJson(converter.toJson(0.1)), 0.1);
  });
}
