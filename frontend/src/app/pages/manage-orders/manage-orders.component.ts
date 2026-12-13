import { ChangeDetectorRef, Component, OnInit, inject } from '@angular/core';
import { finalize } from 'rxjs';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Order, OrderService, STATUSES } from '../../services/order.service';

@Component({
  selector: 'app-manage-orders',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="page wide">
      <h1 class="script">Manage orders</h1>

      <p *ngIf="loading">Loading orders...</p>
      <p class="error" *ngIf="error">{{ error }}</p>
      <p class="success" *ngIf="message">{{ message }}</p>

      <div class="table-wrap" *ngIf="!loading">
        <table>
          <thead>
            <tr>
              <th>ID</th>
              <th>Pickup</th>
              <th>Drop-off</th>
              <th>Package</th>
              <th>Delivery time</th>
              <th>Status</th>
              <th>Action</th>
            </tr>
          </thead>
          <tbody>
            <tr *ngFor="let order of orders">
              <td>{{ order.id }}</td>
              <td>{{ order.pickupLocation }}</td>
              <td>{{ order.dropoffLocation }}</td>
              <td>{{ order.packageDetails }}</td>
              <td>{{ order.deliveryTime | date:'short' }}</td>
              <td>
                <select [ngModel]="order.status"
                        (ngModelChange)="changeStatus(order, $event)"
                        [name]="'status-' + order.id">
                  <option *ngFor="let status of statuses" [value]="status">
                    {{ status }}
                  </option>
                </select>
              </td>
              <td>
                <button class="btn small danger" type="button"
                        [disabled]="deletingId === order.id"
                        (click)="remove(order)">
                  {{ deletingId === order.id ? 'Deleting...' : 'Delete' }}
                </button>
              </td>
            </tr>
            <tr *ngIf="orders.length === 0">
              <td colspan="7" class="center">No orders found.</td>
            </tr>
          </tbody>
        </table>
      </div>

      <button *ngIf="error" class="btn" type="button" (click)="loadOrders()">
        Try again
      </button>
    </div>
  `
})
export class ManageOrdersComponent implements OnInit {
  private readonly changeDetector = inject(ChangeDetectorRef);
  orders: Order[] = [];
  statuses = STATUSES;
  loading = false;
  deletingId: number | null = null;
  error = '';
  message = '';

  constructor(private orderService: OrderService) {}

  ngOnInit(): void {
    this.loadOrders();
  }

  loadOrders(): void {
    this.loading = true;
    this.error = '';

    this.orderService.getAll().pipe(
      finalize(() => this.changeDetector.markForCheck())
    ).subscribe({
      next: data => {
        this.orders = data;
        this.loading = false;
      },
      error: () => {
        this.error = 'Could not load orders.';
        this.loading = false;
      }
    });
  }

  changeStatus(order: Order, status: string): void {
    const previousStatus = order.status;
    this.error = '';
    this.message = '';

    this.orderService.updateStatus(order.id, status).pipe(
      finalize(() => this.changeDetector.markForCheck())
    ).subscribe({
      next: () => {
        order.status = status;
        this.message = `Order #${order.id} status updated.`;
      },
      error: () => {
        order.status = previousStatus;
        this.error = 'Could not update the order status.';
      }
    });
  }

  remove(order: Order): void {
    if (!confirm(`Delete order #${order.id}?`)) return;

    this.deletingId = order.id;
    this.error = '';
    this.message = '';

    this.orderService.delete(order.id).pipe(
      finalize(() => this.changeDetector.markForCheck())
    ).subscribe({
      next: () => {
        this.orders = this.orders.filter(item => item.id !== order.id);
        this.deletingId = null;
        this.message = `Order #${order.id} deleted.`;
      },
      error: () => {
        this.error = 'Could not delete the order.';
        this.deletingId = null;
      }
    });
  }
}
