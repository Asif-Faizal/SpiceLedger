import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import '../../../../core/di/injection.dart';
import '../../../../core/theme/app_theme.dart';
import '../../../../core/theme/components/buttons.dart';
import '../../../../core/theme/components/snackbars.dart';
import '../../../../core/utils/trade_format.dart';
import '../../../../core/widgets/searchable_dropdown.dart';
import '../cubit/record_purchase_cubit.dart';

/// Pops true once the purchase is recorded.
class RecordPurchasePage extends StatelessWidget {
  const RecordPurchasePage({super.key});

  @override
  Widget build(BuildContext context) {
    return BlocProvider(
      create: (_) => getIt<RecordPurchaseCubit>()..load(),
      child: const RecordPurchaseView(),
    );
  }
}

class RecordPurchaseView extends StatefulWidget {
  const RecordPurchaseView({super.key});

  @override
  State<RecordPurchaseView> createState() => _RecordPurchaseViewState();
}

class _RecordPurchaseViewState extends State<RecordPurchaseView> {
  final _quantity = TextEditingController();
  final _price = TextEditingController();
  String? _gradeId;
  DateTime _date = DateUtils.dateOnly(DateTime.now());
  bool _showErrors = false;

  @override
  void dispose() {
    _quantity.dispose();
    _price.dispose();
    super.dispose();
  }

  Future<void> _pickDate() async {
    final picked = await showDatePicker(
      context: context,
      initialDate: _date,
      firstDate: DateTime(2000),
      lastDate: DateTime.now(),
    );
    if (picked != null && mounted) setState(() => _date = picked);
  }

  Future<void> _submit() async {
    setState(() => _showErrors = true);
    final gradeId = _gradeId;
    final quantity = parseAmount(_quantity.text);
    final price = parseAmount(_price.text);
    if (gradeId == null) {
      showErrorSnackbar(context, 'Choose a spice and grade');
      return;
    }
    if (quantity == null || price == null) return;
    final failure = await context.read<RecordPurchaseCubit>().submit(
      spiceGradeId: gradeId,
      quantity: quantity,
      pricePerKg: price,
      date: _date,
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
    return Scaffold(
      appBar: AppBar(title: const Text('Add purchase')),
      body: BlocBuilder<RecordPurchaseCubit, RecordPurchaseState>(
        builder: (context, state) {
          if (state.error != null) {
            return Center(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(state.error!, textAlign: TextAlign.center),
                  TextButton(
                    onPressed: context.read<RecordPurchaseCubit>().load,
                    child: const Text('Try again'),
                  ),
                ],
              ),
            );
          }
          if (state.products == null) {
            return const Center(child: CircularProgressIndicator());
          }
          return _form(state);
        },
      ),
    );
  }

  Widget _form(RecordPurchaseState state) {
    final quantity = parseAmount(_quantity.text);
    final price = parseAmount(_price.text);
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        SearchableDropdown<String>(
          value: _gradeId,
          label: 'Spice and grade',
          hint: 'Choose what you bought',
          items: [
            for (final product in state.products!)
              for (final grade in product.grades)
                if (product.status == 'active' && grade.status == 'active')
                  SearchableDropdownItem(
                    value: grade.id,
                    label: '${product.name} · ${grade.name}',
                  ),
          ],
          onChanged: (gradeId) => setState(() => _gradeId = gradeId),
        ),
        const SizedBox(height: 16),
        ListTile(
          shape: const RoundedRectangleBorder(
            side: BorderSide(color: AppColors.outline),
          ),
          leading: const Icon(Icons.event_outlined),
          title: Text('Bought ${formatPurchaseDate(_date)}'),
          subtitle: const Text('Tap to change the date'),
          onTap: _pickDate,
        ),
        const SizedBox(height: 16),
        _amountField(
          _quantity,
          label: 'Quantity',
          suffix: 'kg',
          error: quantity == null ? 'Enter a quantity' : null,
        ),
        const SizedBox(height: 16),
        _amountField(
          _price,
          label: 'Price per kg',
          prefix: '₹ ',
          error: price == null ? 'Enter a price' : null,
        ),
        const SizedBox(height: 16),
        Row(
          mainAxisAlignment: MainAxisAlignment.spaceBetween,
          children: [
            const Text('Total cost'),
            Text(
              quantity == null || price == null
                  ? '—'
                  : formatRupees(double.parse(quantity) * double.parse(price)),
              style: Theme.of(context).textTheme.titleSmall,
            ),
          ],
        ),
        const SizedBox(height: 24),
        PrimaryButton(
          label: state.submitting ? 'Saving…' : 'Add to stock',
          trailingIcon: Icons.check,
          onPressed: state.submitting ? null : _submit,
        ),
      ],
    );
  }

  /// Each field is its own screen-reader area, apart from the one next to it.
  Widget _amountField(
    TextEditingController controller, {
    required String label,
    required String? error,
    String? prefix,
    String? suffix,
  }) {
    return Semantics(
      container: true,
      child: TextField(
        controller: controller,
        keyboardType: const TextInputType.numberWithOptions(decimal: true),
        decoration: InputDecoration(
          labelText: label,
          prefixText: prefix,
          suffixText: suffix,
          errorText: _showErrors ? error : null,
        ),
        onChanged: (_) => setState(() {}),
      ),
    );
  }
}
