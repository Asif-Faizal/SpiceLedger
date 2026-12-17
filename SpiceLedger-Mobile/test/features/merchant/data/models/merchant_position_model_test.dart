import 'package:flutter_test/flutter_test.dart';
import 'package:spice_ledger/features/merchant/data/models/merchant_position_model.dart';

void main() {
  test('parses a PositionView whose decimals are strings', () {
    final model = MerchantPositionModel.fromJson({
      'userId': 'user-1',
      'spiceGradeId': 'grade-1',
      'totalQty': '50.500',
      'totalCost': '121200.00',
      'avgCost': '2400.00',
      'todayPrice': '2550.75',
      'realizedPnL': '0.10',
      'unrealizedPnL': '-7612.88',
      'updatedAt': '2026-12-16T09:30:00Z',
    });

    expect(model.totalQty, 50.5);
    expect(model.totalCost, 121200);
    expect(model.avgCost, 2400);
    expect(model.todayPrice, 2550.75);
    expect(model.realizedPnL, 0.1);
    expect(model.unrealizedPnL, -7612.88);

    final entity = model.toEntity();
    expect(entity.totalQty, 50.5);
    expect(entity.unrealizedPnL, -7612.88);
  });

  test('toJson writes decimals back as strings', () {
    const model = MerchantPositionModel(
      userId: 'user-1',
      spiceGradeId: 'grade-1',
      totalQty: 1.5,
      totalCost: 3,
      avgCost: 2,
      todayPrice: 2.25,
      realizedPnL: 0.1,
      unrealizedPnL: 0.375,
      updatedAt: '2026-12-16T09:30:00Z',
    );

    final json = model.toJson();
    expect(json['totalQty'], '1.5');
    expect(json['realizedPnL'], '0.1');
    expect(MerchantPositionModel.fromJson(json), model);
  });
}
