import { ChangeDetectorRef, Component, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterLink } from '@angular/router';
import { Order, OrderService, AssignmentStatus } from '../../../services/order.service';

type OrderFilter = 'All' | Extract<AssignmentStatus, 'Awaiting response' | 'Accepted'>;

@Component({
  selector: 'app-assigned-orders',
  standalone: true,
  imports: [CommonModule, RouterLink],
  templateUrl: './assigned-orders.component.html',
  styleUrl: './assigned-orders.component.css'
})
export class AssignedOrdersComponent implements OnInit {
  private readonly orderService = inject(OrderService);
  private readonly cdr = inject(ChangeDetectorRef);

  orders: Order[] = [];
  activeFilter: OrderFilter = 'All';
  readonly filters: OrderFilter[] = ['All', 'Awaiting response', 'Accepted'];

  loading = false;
  error = '';
  message = '';
  busyOrderId: number | null = null;

  ngOnInit(): void {
    this.loadOrders();
  }

  loadOrders(): void {
    this.loading = true;
    this.error = '';

    this.orderService.getCourierOrders().subscribe({
      next: (orders) => {
        this.orders = orders;
        this.loading = false;
        this.cdr.markForCheck();
      },
      error: (err) => {
        this.error = err.error?.error || 'Unable to load assigned orders.';
        this.loading = false;
        this.cdr.markForCheck();
      }
    });
  }

  get visibleOrders(): Order[] {
    if (this.activeFilter === 'All') return this.orders;
    return this.orders.filter(order => order.assignmentStatus === this.activeFilter);
  }

  get totalOrders(): number {
    return this.orders.length;
  }

  get pendingCount(): number {
    return this.orders.filter(order => order.assignmentStatus === 'Awaiting response').length;
  }

  get acceptedCount(): number {
    return this.orders.filter(order => order.assignmentStatus === 'Accepted').length;
  }

  get deliveredCount(): number {
    return this.orders.filter(order => order.status === 'Delivered').length;
  }

  setFilter(filter: OrderFilter): void {
    this.activeFilter = filter;
    this.message = '';
  }

  acceptOrder(order: Order): void {
    this.respond(order, 'accept');
  }

  declineOrder(order: Order): void {
    if (!window.confirm(`Are you sure you want to decline order #${order.id}?`)) return;
    this.respond(order, 'decline');
  }

  private respond(order: Order, decision: 'accept' | 'decline'): void {
    if (order.assignmentStatus !== 'Awaiting response' || this.busyOrderId !== null) return;

    this.busyOrderId = order.id;
    this.error = '';
    this.message = '';

    this.orderService.respondToAssignment(order.id, decision).subscribe({
      next: () => {
        this.busyOrderId = null;
        this.message = decision === 'accept'
          ? `Order #${order.id} accepted successfully!`
          : `Order #${order.id} declined and returned to the unassigned queue.`;

        this.loadOrders();
      },
      error: (err) => {
        this.busyOrderId = null;
        this.error = err.error?.error || `Unable to ${decision} this order.`;
        this.cdr.markForCheck();
      }
    });
  }
}