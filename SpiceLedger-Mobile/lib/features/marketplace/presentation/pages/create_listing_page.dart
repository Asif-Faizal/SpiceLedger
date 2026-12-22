import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import '../../../../core/di/injection.dart';
import '../../../../core/theme/app_theme.dart';
import '../../../../core/theme/components/buttons.dart';
import '../../../../core/theme/components/snackbars.dart';
import '../../../../core/widgets/searchable_dropdown.dart';
import '../../../../core/utils/trade_format.dart';
import '../../../merchant/presentation/pages/record_purchase_page.dart';
import '../../domain/entities/listing_entity.dart';
import '../cubit/create_listing_cubit.dart';
import '../widgets/listing_widgets.dart';
import '../widgets/marketplace_format.dart';

/// Pops true once the listing is created.
class CreateListingPage extends StatelessWidget {
  const CreateListingPage({super.key});

  @override
  Widget build(BuildContext context) {
    return BlocProvider(
      create: (_) => getIt<CreateListingCubit>()..load(),
      child: const CreateListingView(),
    );
  }
}

class CreateListingView extends StatefulWidget {
  const CreateListingView({super.key});

  @override
  State<CreateListingView> createState() => _CreateListingViewState();
}

class _CreateListingViewState extends State<CreateListingView> {
  /// Selected purchases, by buy lot id.
  final _quantities = <String, TextEditingController>{};
  final _minPrice = TextEditingController();
  DateTime? _expiresAt;
  bool _showErrors = false;

  @override
  void dispose() {
    _clearSelection();
    _minPrice.dispose();
    super.dispose();
  }

  void _clearSelection() {
    for (final controller in _quantities.values) {
      controller.dispose();
    }
    _quantities.clear();
  }

  void _selectGrade(String? gradeId) {
    if (gradeId == null) return;
    setState(_clearSelection);
    context.read<CreateListingCubit>().selectGrade(gradeId);
  }

  void _toggle(SellableLotEntity lot, bool selected) {
    setState(() {
      if (selected) {
        _quantities[lot.buyLotId] = TextEditingController(
          text: _plain(lot.availableQty),
        );
      } else {
        _quantities.remove(lot.buyLotId)?.dispose();
      }
    });
  }

  /// "12.5", without the grouping commas used for display.
  static String _plain(double value) =>
      value.toStringAsFixed(4).replaceFirst(RegExp(r'\.?0+$'), '');

  String? _quantityError(SellableLotEntity lot) {
    final amount = parseAmount(_quantities[lot.buyLotId]!.text);
    if (amount == null) return 'Enter a quantity';
    if (double.parse(amount) > lot.availableQty) {
      return 'Only ${formatKg(lot.availableQty)} free';
    }
    return null;
  }

  String? get _minPriceError =>
      _minPrice.text.trim().isEmpty || parseAmount(_minPrice.text) != null
      ? null
      : 'Enter a price, or leave this empty';

  Future<void> _pickExpiry() async {
    final now = DateTime.now();
    final day = await showDatePicker(
      context: context,
      initialDate: _expiresAt ?? now.add(const Duration(days: 1)),
      firstDate: now,
      lastDate: now.add(const Duration(days: 89)),
    );
    if (day == null || !mounted) return;
    final time = await showTimePicker(
      context: context,
      initialTime: TimeOfDay.fromDateTime(_expiresAt ?? now),
    );
    if (time == null || !mounted) return;
    setState(
      () => _expiresAt = DateTime(
        day.year,
        day.month,
        day.day,
        time.hour,
        time.minute,
      ),
    );
  }

  Future<void> _submit(List<SellableLotEntity> lots) async {
    setState(() => _showErrors = true);
    if (_quantities.isEmpty) {
      showErrorSnackbar(context, 'Select at least one purchase');
      return;
    }
    final selected = lots.where((l) => _quantities.containsKey(l.buyLotId));
    if (selected.any((l) => _quantityError(l) != null) ||
        _minPriceError != null) {
      return;
    }
    final expiresAt = _expiresAt;
    if (expiresAt != null && !expiresAt.isAfter(DateTime.now())) {
      showErrorSnackbar(context, 'The end time must be in the future');
      return;
    }
    final failure = await context.read<CreateListingCubit>().submit(
      quantities: {
        for (final entry in _quantities.entries)
          entry.key: parseAmount(entry.value.text)!,
      },
      minPrice: parseAmount(_minPrice.text),
      expiresAt: expiresAt,
    );
    if (!mounted) return;
    if (failure == null) {
      Navigator.pop(context, true);
    } else {
      showErrorSnackbar(context, failure);
    }
  }

  @override
  Widget build(BuildContext context) {
    final cubit = context.read<CreateListingCubit>();
    return Scaffold(
      appBar: AppBar(title: const Text('List stock')),
      body: BlocBuilder<CreateListingCubit, CreateListingState>(
        builder: (context, state) {
          final grades = state.grades;
          if (grades == null) {
            return state.error == null
                ? const Center(child: CircularProgressIndicator())
                : CenteredMessage(state.error!, onAction: cubit.load);
          }
          if (grades.isEmpty) {
            return CenteredMessage(
              'You have no stock to list yet.',
              actionLabel: 'Add a purchase',
              onAction: () async {
                final added = await Navigator.push<bool>(
                  context,
                  MaterialPageRoute(builder: (_) => const RecordPurchasePage()),
                );
                if (added == true) await cubit.load();
              },
            );
          }
          return ListView(
            padding: const EdgeInsets.all(16),
            children: [
              SearchableDropdown<String>(
                value: state.gradeId,
                label: 'Spice and grade',
                hint: 'Choose from your stock',
                items: [
                  for (final grade in grades)
                    SearchableDropdownItem(value: grade.id, label: grade.label),
                ],
                onChanged: _selectGrade,
              ),
              const SizedBox(height: 24),
              if (state.gradeId != null) ..._stock(context, state),
            ],
          );
        },
      ),
    );
  }

  List<Widget> _stock(BuildContext context, CreateListingState state) {
    final cubit = context.read<CreateListingCubit>();
    final text = Theme.of(context).textTheme;
    if (state.error != null) {
      return [
        Text(state.error!),
        TextButton(
          onPressed: () => cubit.selectGrade(state.gradeId!),
          child: const Text('Try again'),
        ),
      ];
    }
    final lots = state.lots;
    if (lots == null) {
      return const [Center(child: CircularProgressIndicator())];
    }
    final total = _quantities.values
        .map((c) => double.tryParse(parseAmount(c.text) ?? '') ?? 0)
        .fold(0.0, (a, b) => a + b);
    return [
      Text('Your purchases', style: text.titleSmall),
      const SizedBox(height: 4),
      Text(
        'Pick one or more. Buyers see each purchase date and its quantity, '
        'but not what you paid.',
        style: text.bodySmall,
      ),
      const SizedBox(height: 12),
      for (final lot in lots) _lotTile(lot),
      const SizedBox(height: 12),
      Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          const Text('Total to list'),
          Text(formatKg(total), style: text.titleSmall),
        ],
      ),
      const SizedBox(height: 24),
      Semantics(
        container: true,
        child: TextField(
          controller: _minPrice,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          decoration: InputDecoration(
            labelText: 'Minimum bid per kg (optional)',
            prefixText: '₹ ',
            errorText: _showErrors ? _minPriceError : null,
          ),
          onChanged: (_) => setState(() {}),
        ),
      ),
      const SizedBox(height: 16),
      ListTile(
        shape: const RoundedRectangleBorder(
          side: BorderSide(color: AppColors.outline),
        ),
        leading: const Icon(Icons.schedule),
        title: Text(
          _expiresAt == null
              ? 'No end time'
              : 'Ends ${formatMoment(_expiresAt!)}',
        ),
        subtitle: Text(
          _expiresAt == null
              ? 'Stays open until you close it. Tap to set an end time.'
              : 'Sold to the highest bidder at this time.',
        ),
        trailing: _expiresAt == null
            ? null
            : IconButton(
                tooltip: 'Remove end time',
                icon: const Icon(Icons.close),
                onPressed: () => setState(() => _expiresAt = null),
              ),
        onTap: _pickExpiry,
      ),
      const SizedBox(height: 24),
      PrimaryButton(
        label: state.submitting ? 'Listing…' : 'List on marketplace',
        trailingIcon: Icons.storefront,
        onPressed: state.submitting ? null : () => _submit(lots),
      ),
    ];
  }

  Widget _lotTile(SellableLotEntity lot) {
    final controller = _quantities[lot.buyLotId];
    final free = lot.availableQty > 0;
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: DecoratedBox(
        decoration: BoxDecoration(
          border: Border.all(
            color: controller == null
                ? AppColors.outline
                : AppColors.blueAccent,
          ),
        ),
        child: Column(
          children: [
            CheckboxListTile(
              value: controller != null,
              onChanged: free ? (value) => _toggle(lot, value!) : null,
              controlAffinity: ListTileControlAffinity.leading,
              title: Text('Bought ${formatPurchaseDate(lot.purchaseDate)}'),
              subtitle: Text(
                [
                  '${formatKg(lot.availableQty)} free',
                  'cost ${formatPerKg(lot.purchasePrice)}',
                  if (lot.reservedQty > 0)
                    '${formatKg(lot.reservedQty)} already listed',
                ].join(' · '),
              ),
            ),
            if (controller != null)
              Padding(
                padding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
                child: Semantics(
                  container: true,
                  child: TextField(
                    controller: controller,
                    keyboardType: const TextInputType.numberWithOptions(
                      decimal: true,
                    ),
                    decoration: InputDecoration(
                      labelText: 'Quantity to list',
                      suffixText: 'kg',
                      errorText: _quantityError(lot),
                    ),
                    onChanged: (_) => setState(() {}),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}
