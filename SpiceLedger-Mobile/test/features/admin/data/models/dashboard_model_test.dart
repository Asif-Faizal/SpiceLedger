import 'package:flutter_test/flutter_test.dart';
import 'package:spice_ledger/features/admin/data/models/dashboard_model.dart';

void main() {
  test('parses an adminDashboard whose decimals are strings', () {
    final model = AdminDashboardModel.fromJson({
      'totalUsers': 4,
      'totalProducts': 7,
      'totalTransactions': 31,
      'totalVolume': '1250.500',
      'topProducts': [
        {'name': 'Cardamom', 'volume': '0.10'},
      ],
      'recentTransactions': [
        {
          'id': 'txn-1',
          'userId': 'user-1',
          'spiceGradeId': 'grade-1',
          'type': 'SELL',
          'quantity': '2.500',
          'price': '2450.25',
          'tradeDate': '2026-12-16',
          'createdAt': '2026-12-16T09:30:00Z',
        },
      ],
    });

    expect(model.totalUsers, 4);
    expect(model.totalVolume, 1250.5);
    expect(model.topProducts.single.volume, 0.1);
    expect(model.recentTransactions.single.quantity, 2.5);
    expect(model.recentTransactions.single.price, 2450.25);
  });
}
