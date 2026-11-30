import { ChangeDetectorRef, Component, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { OrderDetails, OrderService } from '../../../services/order.service';

type NextStatus = 'Picked Up' | 'In Transit' | 'Delivered';

@Component({
  selector: 'app-update-status',
  standalone: true,
  imports: [CommonModule, RouterLink],
  templateUrl: './update-status.component.html',
  styleUrl: './update-status.component.css'
})
export class UpdateStatusComponent implements OnInit {

  private readonly route = inject(ActivatedRoute);
  private readonly orderService = inject(OrderService);
  private readonly cdr = inject(ChangeDetectorRef);

  order: OrderDetails | null = null;

  loading = false;
  saving = false;
  message = '';
  error = '';

  readonly steps = [
    'Pending',
    'Picked Up',
    'In Transit',
    'Delivered'
  ];

  ngOnInit(): void {
    this.route.paramMap.subscribe(params => {
      const id = Number(params.get('id'));

      this.order = null;
      this.message = '';
      this.error = '';

      if (!Number.isInteger(id) || id <= 0) {
        this.error = 'Invalid order number.';
        return;
      }

      this.loadOrder(id);
    });
  }

  // Get the real order from the backend
  loadOrder(id: number): void {
    this.loading = true;
    this.error = '';

    this.orderService.getOrderDetails(id).subscribe({
      next: (order) => {
        this.order = order;
        this.loading = false;
        this.cdr.markForCheck();
      },
      error: (err) => {
        this.order = null;
        this.loading = false;
        this.error = err.error?.error || 'Unable to load this delivery.';
        this.cdr.markForCheck();
      }
    });
  }

  // Current delivery progress
  get currentStepIndex(): number {
    if (!this.order) return -1;
    return this.steps.indexOf(this.order.status);
  }

  // Determine the next allowed status
  get nextStatus(): NextStatus | null {
    if (!this.order) return null;

    switch (this.order.status) {
      case 'Pending':
        return 'Picked Up';

      case 'Picked Up':
        return 'In Transit';

      case 'In Transit':
        return 'Delivered';

      default:
        return null;
    }
  }

  // Only accepted orders can be updated
  get canUpdate(): boolean {
    return this.order?.assignmentStatus === 'Accepted'
      && this.nextStatus !== null
      && !this.saving;
  }

  get isDelivered(): boolean {
    return this.order?.status === 'Delivered';
  }

  // Update the real order in MySQL
  updateStatus(): void {
    if (!this.order || !this.canUpdate) return;

    const next = this.nextStatus;

    if (!next) return;

    const orderId = this.order.id;

    this.saving = true;
    this.error = '';
    this.message = '';

    this.orderService.updateCourierStatus(orderId, next).subscribe({
      next: () => {
        this.saving = false;
        this.message = `Package #${orderId} updated to ${next}!`;

        // Fetch the latest status from the database
        this.loadOrder(orderId);
      },
      error: (err) => {
        this.saving = false;
        this.error = err.error?.error || 'Unable to update delivery status.';
        this.cdr.markForCheck();
      }
    });
  }
}