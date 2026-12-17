import 'package:freezed_annotation/freezed_annotation.dart';

/// Reads a GraphQL `Decimal` value as a [double].
///
/// The backend sends `Decimal` as a JSON string (for example `"0.10"`) so the
/// value is not rounded on the wire. Older responses and some REST payloads
/// send a JSON number instead, so both shapes are accepted.
///
/// Throws a [FormatException] for anything that is not a number or a numeric
/// string, so a bad payload fails loudly instead of showing a wrong amount.
double parseDecimal(Object? value) {
  if (value is num) return value.toDouble();
  if (value is String) {
    final parsed = double.tryParse(value.trim());
    if (parsed != null) return parsed;
  }
  throw FormatException('Expected a decimal string or number', value);
}

/// Like [parseDecimal], but returns `null` for a missing value.
double? parseDecimalOrNull(Object? value) =>
    value == null ? null : parseDecimal(value);

/// json_serializable converter for non-null GraphQL `Decimal` fields.
///
/// Serializes back to a string, the same shape the backend sends.
class DecimalConverter implements JsonConverter<double, Object> {
  const DecimalConverter();

  @override
  double fromJson(Object json) => parseDecimal(json);

  @override
  Object toJson(double object) => object.toString();
}
