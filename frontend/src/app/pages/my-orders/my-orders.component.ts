import { ChangeDetectorRef, Component, OnInit, inject } from '@angular/core';
import { finalize } from 'rxjs';
import { CommonModule } from '@angular/common';
import { RouterLink } from '@angular/router';
import { Order, OrderService } from '../../services/order.service';

@Component({
  selector: 'app-my-orders',
  standalone: true,
  imports: [CommonModule, RouterLink],
  template: `
    <div class="page">
      <h1 class="script">My orders</h1>

      <p *ngIf="loading">Loading your orders...</p>
      <p class="error" *ngIf="error">{{ error }}</p>

      <div *ngIf="!loading && !error && orders.length === 0" class="center">
        <img src="assets/star.png" alt="" height="100">
        <p>No orders yet. <a routerLink="/create-order">Create your first order</a></p>
      </div>

      <div class="card" *ngFor="let order of orders">
        <span class="badge" [ngClass]="order.status">{{ order.status }}</span>
        <p>
          <b>From:</b> {{ order.pickupLocation }}<br>
          <b>To:</b> {{ order.dropoffLocation }}
        </p>
        <p><b>Package:</b> {{ order.packageDetails }}</p>
        <p><b>Delivery time:</b> {{ order.deliveryTime | date:'medium' }}</p>
        <p><b>Order #:</b> {{ order.id }}</p>
        <a [routerLink]="['/orders', order.id]" class="btn small"> View Details </a>
      </div>

      <button *ngIf="!loading && error" class="btn" type="button" (click)="loadOrders()">
        Try again
      </button>
    </div>
  `
})
export class MyOrdersComponent implements OnInit {
  private readonly changeDetector = inject(ChangeDetectorRef);
  orders: Order[] = [];
  loading = false;
  error = '';

  constructor(private orderService: OrderService) {}

  ngOnInit(): void {
    this.loadOrders();
  }

  loadOrders(): void {
    this.loading = true;
    this.error = '';

    this.orderService.getMyOrders().pipe(
      finalize(() => this.changeDetector.markForCheck())
    ).subscribe({
      next: data => {
        this.orders = data;
        this.loading = false;
      },
      error: () => {
        this.error = 'Could not load your orders. Please try again.';
        this.loading = false;
      }
    });
  }
}
