import { ChangeDetectorRef, Component, inject } from '@angular/core';
import { finalize } from 'rxjs';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { CreateOrderData, OrderService } from '../../services/order.service';

@Component({
  selector: 'app-create-order',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="page">
      <h1 class="script">Your package, your way</h1>

      <form #formElement="ngForm" (ngSubmit)="submit()">
        <div class="field">
          <label for="pickup">Pickup location</label>
          <input id="pickup" name="pickupLocation"
                 [(ngModel)]="order.pickupLocation" required>
        </div>

        <div class="field">
          <label for="dropoff">Drop-off location</label>
          <input id="dropoff" name="dropoffLocation"
                 [(ngModel)]="order.dropoffLocation" required>
        </div>

        <div class="field">
          <label for="details">Package details</label>
          <textarea id="details" name="packageDetails" rows="3"
                    [(ngModel)]="order.packageDetails" required></textarea>
        </div>

        <div class="field">
          <label for="deliveryTime">Delivery time</label>
          <input id="deliveryTime" name="deliveryTime" type="datetime-local"
                 [min]="minimumDateTime" [(ngModel)]="order.deliveryTime" required>
        </div>

        <p class="error" *ngIf="error">{{ error }}</p>
        <button class="btn" type="submit"
                [disabled]="formElement.invalid || loading">
          {{ loading ? 'Creating order...' : 'Create order' }}
        </button>
      </form>
    </div>
  `
})
export class CreateOrderComponent {
  private readonly changeDetector = inject(ChangeDetectorRef);
  order: CreateOrderData = {
    pickupLocation: '',
    dropoffLocation: '',
    packageDetails: '',
    deliveryTime: ''
  };
  error = '';
  loading = false;
  minimumDateTime = this.getCurrentDateTime();

  constructor(private orders: OrderService, private router: Router) {}

  private getCurrentDateTime(): string {
    const now = new Date();
    const localDate = new Date(now.getTime() - now.getTimezoneOffset() * 60000);
    return localDate.toISOString().slice(0, 16);
  }

  submit(): void {
    if (this.loading) return;

    this.loading = true;
    this.error = '';

    this.orders.create(this.order).pipe(
      finalize(() => this.changeDetector.markForCheck())
    ).subscribe({
      next: () => this.router.navigate(['/my-orders']),
      error: err => {
        this.error = err.error?.error || err.error?.message || 'Could not create the order. Please try again.';
        this.loading = false;
      }
    });
  }
}
