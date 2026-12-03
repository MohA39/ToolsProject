import { ChangeDetectorRef, Component, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { OrderDetails, OrderService } from '../../services/order.service';

@Component({
  selector: 'app-order-details',
  standalone: true,
  imports: [CommonModule, RouterLink],
  templateUrl: './order-details.component.html',
  styleUrl: './order-details.component.css'
})
export class OrderDetailsComponent implements OnInit {

  private readonly route = inject(ActivatedRoute);
  private readonly orderService = inject(OrderService);
  private readonly changeDetector = inject(ChangeDetectorRef);

  readonly steps = [
    'Pending',
    'Picked Up',
    'In Transit',
    'Delivered'
  ];

  order: OrderDetails | null = null;

  loading = false;
  cancelling = false;
  error = '';
  message = '';

  // Find the current step in the delivery progress
  get currentStepIndex(): number {
    if (!this.order) return -1;
    return this.steps.indexOf(this.order.status);
  }

  // Check whether this order is cancelled
  get isCancelled(): boolean {
    return this.order?.status === 'Cancelled';
  }

  ngOnInit(): void {

    // Read the real order ID from the URL
    this.route.paramMap.subscribe(params => {

      const id = Number(params.get('id'));

      this.order = null;
      this.error = '';
      this.message = '';

      if (!Number.isInteger(id) || id <= 0) {
        this.error = 'Invalid order number.';
        return;
      }

      this.loadOrder(id);
    });
  }

  // Retrieve actual order details from the backend
  loadOrder(id: number): void {

    this.loading = true;
    this.error = '';
    this.orderService.getOrderDetails(id).subscribe({

      next: (order) => {
        this.order = order;
        this.loading = false;
        this.changeDetector.markForCheck();
      },

      error: (err) => {

        this.order = null;
        this.loading = false;
        this.error = err.error?.error || 'Unable to load this order. Please try again.';
        this.changeDetector.markForCheck();
      }

    });
  }

  // Cancel a pending order using the real backend
  cancelPending(): void {

    if (
      !this.order ||
      this.order.status !== 'Pending' ||
      this.cancelling
    ) {
      return;
    }

    const confirmed = window.confirm(`Are you sure you want to cancel order #${this.order.id}?`);

    if (!confirmed) return;

    this.cancelling = true;
    this.error = '';
    this.message = '';

    const orderId = this.order.id;

    this.orderService.cancelOrder(orderId).subscribe({

      next: (updatedOrder) => {

        this.cancelling = false;

        // Update the displayed order status
        if (this.order) {
          this.order = {
            ...this.order,
            status: updatedOrder.status
          };
        }

        this.message = `Order #${orderId} was cancelled successfully!`;
        this.changeDetector.markForCheck();
      },

      error: (err) => {
        this.cancelling = false;
        this.error = err.error?.error || 'Unable to cancel this order.';
        this.changeDetector.markForCheck();
      }

    });
  }
}