import 'package:flutter_test/flutter_test.dart';
import 'package:spice_ledger/features/merchant/data/models/merchant_dashboard_model.dart';

/// A `merchantDashboard` payload shaped like the GraphQL gateway's response:
/// every `Decimal` field is a JSON string, every `Int` field is a number.
Map<String, dynamic> backendDashboardJson() => {
      'summary': {
        'portfolioValue': '15250.50',
        'totalCost': '14000.00',
        'totalRealizedPnL': '320.10',
        'totalUnrealizedPnL': '1250.50',
        'netPnL': '1570.60',
        'openPositions': 3,
        'totalQuantityKg': '125.750',
        'tradesInPeriod': 12,
        'buyVolumeInPeriod': '80.000',
        'sellVolumeInPeriod': '0.10',
      },
      'holdings': [
        {
          'spiceGradeId': 'grade-1',
          'productName': 'Cardamom',
          'gradeName': '8mm Bold',
          'quantity': '50.500',
          'avgCost': '2400.00',
          'todayPrice': '2550.75',
          'marketValue': '128812.88',
          'costBasis': '121200.00',
          'unrealizedPnL': '7612.88',
          'unrealizedPnLPercent': '6.28',
          'realizedPnL': '-120.40',
          'weightPercent': '42.50',
        },
      ],
      'portfolioMix': [
        {'label': 'Cardamom', 'value': '128812.88', 'quantity': '50.500'},
      ],
      'pnlTrend': [
        {
          'date': '2026-12-16',
          'dailyRealizedPnL': '0.10',
          'cumulativeRealizedPnL': '320.10',
        },
      ],
      'activityTrend': [
        {
          'date': '2026-12-16',
          'buyQuantity': '10.000',
          'sellQuantity': '0.000',
          'buyCount': 2,
          'sellCount': 0,
        },
      ],
      'recentTransactions': [
        {
          'id': 'txn-1',
          'userId': 'user-1',
          'spiceGradeId': 'grade-1',
          'type': 'BUY',
          'quantity': '10.000',
          'price': '2450.25',
          'tradeDate': '2026-12-16',
          'createdAt': '2026-12-16T09:30:00Z',
        },
      ],
      'insights': [
        {
          'kind': 'concentration',
          'title': 'Heavy in Cardamom',
          'body': 'Cardamom is 42.5% of your portfolio.',
          'spiceGradeId': null,
          'severity': 'info',
        },
      ],
      'movers': [
        {
          'spiceGradeId': 'grade-1',
          'productName': 'Cardamom',
          'gradeName': '8mm Bold',
          'todayPrice': '2550.75',
          'previousPrice': '2500.00',
          'changePercent': '2.03',
          'direction': 'up',
        },
      ],
    };

void main() {
  test('parses a dashboard whose decimals are strings', () {
    final model = MerchantDashboardModel.fromJson(backendDashboardJson());

    final summary = model.summary;
    expect(summary.portfolioValue, 15250.50);
    expect(summary.totalCost, 14000);
    expect(summary.totalRealizedPnL, 320.10);
    expect(summary.totalUnrealizedPnL, 1250.50);
    expect(summary.netPnL, 1570.60);
    expect(summary.openPositions, 3);
    expect(summary.totalQuantityKg, 125.75);
    expect(summary.tradesInPeriod, 12);
    expect(summary.buyVolumeInPeriod, 80);
    expect(summary.sellVolumeInPeriod, 0.1);

    final holding = model.holdings.single;
    expect(holding.quantity, 50.5);
    expect(holding.avgCost, 2400);
    expect(holding.todayPrice, 2550.75);
    expect(holding.marketValue, 128812.88);
    expect(holding.costBasis, 121200);
    expect(holding.unrealizedPnL, 7612.88);
    expect(holding.unrealizedPnLPercent, 6.28);
    expect(holding.realizedPnL, -120.40);
    expect(holding.weightPercent, 42.5);

    final mix = model.portfolioMix.single;
    expect(mix.value, 128812.88);
    expect(mix.quantity, 50.5);

    final pnl = model.pnlTrend.single;
    expect(pnl.dailyRealizedPnL, 0.1);
    expect(pnl.cumulativeRealizedPnL, 320.10);

    final activity = model.activityTrend.single;
    expect(activity.buyQuantity, 10);
    expect(activity.sellQuantity, 0);
    expect(activity.buyCount, 2);

    final txn = model.recentTransactions.single;
    expect(txn.quantity, 10);
    expect(txn.price, 2450.25);

    expect(model.insights.single.spiceGradeId, isNull);

    final mover = model.movers.single;
    expect(mover.todayPrice, 2550.75);
    expect(mover.previousPrice, 2500);
    expect(mover.changePercent, 2.03);
  });

  test('still parses decimals sent as JSON numbers', () {
    final json = backendDashboardJson();
    json['summary'] = <String, dynamic>{
      ...json['summary'] as Map<String, dynamic>,
      'portfolioValue': 15250.5,
    };
    json['holdings'] = [
      <String, dynamic>{
        ...(json['holdings'] as List).single as Map<String, dynamic>,
        'weightPercent': 42,
      },
    ];

    final model = MerchantDashboardModel.fromJson(json);

    expect(model.summary.portfolioValue, 15250.5);
    expect(model.holdings.single.weightPercent, 42.0);
  });

  test('maps to the entity without losing values', () {
    final entity =
        MerchantDashboardModel.fromJson(backendDashboardJson()).toEntity();

    expect(entity.summary.netPnL, 1570.60);
    expect(entity.holdings.single.weightPercent, 42.5);
    expect(entity.recentTransactions.single.price, 2450.25);
  });

  test('fails loudly on a non-numeric decimal', () {
    final json = backendDashboardJson();
    (json['summary'] as Map<String, dynamic>)['netPnL'] = 'n/a';

    expect(
      () => MerchantDashboardModel.fromJson(json),
      throwsFormatException,
    );
  });
}
