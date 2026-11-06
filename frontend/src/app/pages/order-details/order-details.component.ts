
import { ChangeDetectorRef, Component, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { Order, OrderService } from '../../services/order.service';

// Information about the courier delivering the package
interface CourierInfo {
  name: string;
  contact: string;
}

// Extend the existing Order model with courier information
interface OrderDetailsView extends Order {
  courier?: CourierInfo | null;
}

// Demo orders for testing without a backend
const SAMPLE_ORDERS: OrderDetailsView[] = [
  {
    id: 1001,
    pickupLocation: 'New Cairo, Cairo',
    dropoffLocation: 'Maadi, Cairo',
    packageDetails: 'A small box with handmade accessories',
    deliveryTime: '2026-11-10T14:30:00',
    status: 'Pending',
    courier: null
  },
  {
    id: 1002,
    pickupLocation: 'Nasr City, Cairo',
    dropoffLocation: 'Sheikh Zayed, Giza',
    packageDetails: 'Clothing order - 2 items',
    deliveryTime: '2026-11-09T12:00:00',
    status: 'In Transit',
    courier: {
      name: 'Demo Courier',
      contact: 'Not available in preview'
    }
  },
  {
    id: 1003,
    pickupLocation: 'Heliopolis, Cairo',
    dropoffLocation: 'Dokki, Giza',
    packageDetails: 'Books and stationery',
    deliveryTime: '2026-11-05T16:00:00',
    status: 'Delivered',
    courier: {
      name: 'Demo Courier',
      contact: 'Not available in preview'
    }
  }
];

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

  readonly sampleIds = [1001, 1002, 1003];

  order: OrderDetailsView | null = null;

  isDemo = false;
  loading = false;
  error = '';
  message = '';

  // Find the current delivery step
  get currentStepIndex(): number {
    if (!this.order) return -1;

    return this.steps.indexOf(this.order.status);
  }

  // Check if the order has been cancelled
  get isCancelled(): boolean {
    return this.order?.status === 'Cancelled';
  }

  ngOnInit(): void {

    // Check whether we are opening the demo page
    this.isDemo = this.route.snapshot.data['demo'] === true;

    // Read the order ID from the URL
    this.route.paramMap.subscribe(params => {

      const id = Number(params.get('id'));

      this.order = null;
      this.error = '';
      this.message = '';

      if (!Number.isInteger(id) || id <= 0) {
        this.error = 'Invalid order number.';
        return;
      }

      // Load sample data without using the backend
      if (this.isDemo) {

        const sample = SAMPLE_ORDERS.find(item => item.id === id);

        this.order = sample
          ? {
              ...sample,
              courier: sample.courier ? { ...sample.courier } : null
            }
          : null;

        if (!this.order) {
          this.error = 'This sample order was not found.';
        }

        return;
      }

      // Load actual orders using the existing OrderService
      this.loading = true;

      this.orderService.getMyOrders().subscribe({

        next: orders => {

          this.order = orders.find(item => item.id === id) ?? null;

          this.error = this.order
            ? ''
            : 'Order not found in your account.';

          this.loading = false;
          this.changeDetector.markForCheck();
        },

        error: () => {

          this.error =
            'Unable to load this order. Please try again when the backend is available.';

          this.loading = false;
          this.changeDetector.markForCheck();
        }

      });

    });
  }

  // Cancel a pending order
  cancelPending(): void {

    if (!this.order || this.order.status !== 'Pending') {
      return;
    }

    // Real cancellation needs a backend endpoint
    if (!this.isDemo) {
      this.message =
        'Real order cancellation will be available after backend integration.';
      return;
    }

    const confirmed = window.confirm(
      `Cancel sample order #${this.order.id}?`
    );

    if (!confirmed) return;

    this.order = {
      ...this.order,
      status: 'Cancelled'
    };

    this.message =
      'Sample order cancelled! Refreshing the page resets this demo.';
  }
}