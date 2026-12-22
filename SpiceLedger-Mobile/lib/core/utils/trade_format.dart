import 'package:intl/intl.dart';

final _number = NumberFormat('#,##,##0.####', 'en_IN');
final _day = DateFormat('d MMM yyyy');
final _amount = RegExp(r'^\d{1,14}(\.\d{1,4})?$');

String formatKg(double value) => '${_number.format(value)} kg';

String formatRupees(double value) => '₹${_number.format(value)}';

String formatPerKg(double value) => '${formatRupees(value)}/kg';

String formatPurchaseDate(DateTime date) => _day.format(date);

/// The exact text to send, or null when it is not a positive amount with at
/// most 4 decimals.
String? parseAmount(String input) {
  final text = input.trim();
  if (!_amount.hasMatch(text) || double.parse(text) <= 0) return null;
  return text;
}
