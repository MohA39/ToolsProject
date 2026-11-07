import { ChangeDetectorRef, Component, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { forkJoin } from 'rxjs';
import { AdminCourier, AdminOrder, OrderService } from '../../../services/order.service';

type AssignmentFilter = 'All' | 'Assigned' | 'Unassigned' | 'Completed';

@Component({
  selector: 'app-courier-assignments',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './courier-assignments.component.html',
  styleUrl: './courier-assignments.component.css'
})
export class CourierAssignmentsComponent implements OnInit {

  private readonly orderService = inject(OrderService);
  private readonly cdr = inject(ChangeDetectorRef);

  orders: AdminOrder[] = [];
  couriers: AdminCourier[] = [];
  selectedCourier: Record<number, string> = {};
  searchTerm = '';
  activeFilter: AssignmentFilter = 'All';
  loading = false;
  savingOrderId: number | null = null;
  message = '';
  error = '';

  readonly filters: AssignmentFilter[] = [
    'All',
    'Assigned',
    'Unassigned',
    'Completed'
  ];

  ngOnInit(): void {
    this.loadOrders();
  }

  // Get real orders and couriers from the backend
  loadOrders(): void {
    this.loading = true;
    this.error = '';

    forkJoin({
      orders: this.orderService.getAdminAssignmentOrders(),
      couriers: this.orderService.getCouriers()
    }).subscribe({
      next: ({ orders, couriers }) => {
        this.orders = orders;
        this.couriers = couriers;

        this.selectedCourier = {};

        for (const order of orders) {
          this.selectedCourier[order.id] =
            order.courierId?.toString() ?? '';
        }

        this.loading = false;
        this.cdr.markForCheck();
      },
      error: (err) => {
        this.loading = false;
        this.error = err.error?.error ||
          'Unable to load courier assignments.';
        this.cdr.markForCheck();
      }
    });
  }

  get totalOrders(): number {
    return this.orders.length;
  }

  get assignedCount(): number {
    return this.orders.filter(
      order => order.courierId !== null
    ).length;
  }

  get unassignedCount(): number {
    return this.orders.filter(
      order => order.courierId === null
    ).length;
  }

  get completedCount(): number {
    return this.orders.filter(
      order => order.status === 'Delivered'
    ).length;
  }

  // Search and filter real orders
  get filteredOrders(): AdminOrder[] {
    let result = [...this.orders];

    switch (this.activeFilter) {
      case 'Assigned':
        result = result.filter(
          order => order.courierId !== null
        );
        break;

      case 'Unassigned':
        result = result.filter(
          order => order.courierId === null
        );
        break;

      case 'Completed':
        result = result.filter(
          order => order.status === 'Delivered'
        );
        break;
    }

    const search = this.searchTerm.toLowerCase().trim();

    if (search) {
      result = result.filter(order => {
        const courierName = this.getCourierName(order.courierId);

        return (
          order.id.toString().includes(search) ||
          order.pickupLocation.toLowerCase().includes(search) ||
          order.dropoffLocation.toLowerCase().includes(search) ||
          courierName.toLowerCase().includes(search)
        );
      });
    }

    return result;
  }

  getCourierName(id: number | null): string {
    if (id === null) return 'Not assigned';

    return this.couriers.find(
      courier => courier.id === id
    )?.name ?? `Courier #${id}`;
  }

  setFilter(filter: AssignmentFilter): void {
    this.activeFilter = filter;
  }

  // Delivered and cancelled orders cannot be reassigned
  isLocked(order: AdminOrder): boolean {
    return (
      order.status === 'Delivered' ||
      order.status === 'Cancelled'
    );
  }

  // Check if admin selected a different valid courier
  canSave(order: AdminOrder): boolean {
    const selectedId = Number(this.selectedCourier[order.id]);

    return (
      !this.loading &&
      !this.isLocked(order) &&
      this.savingOrderId === null &&
      Number.isInteger(selectedId) &&
      selectedId > 0 &&
      selectedId !== order.courierId &&
      this.couriers.some(courier => courier.id === selectedId)
    );
  }

  // Assign or reassign a real courier
  saveAssignment(order: AdminOrder): void {
    if (!this.canSave(order)) return;

    const courierId = Number(this.selectedCourier[order.id]);
    const courierName = this.getCourierName(courierId);

    const confirmed = window.confirm(
      `Assign order #${order.id} to ${courierName}?`
    );

    if (!confirmed) return;

    this.savingOrderId = order.id;
    this.error = '';
    this.message = '';

    this.orderService.assignCourier(order.id, courierId).subscribe({
      next: () => {
        this.savingOrderId = null;
        this.message =
          `Order #${order.id} assigned to ${courierName} successfully!`;

        this.loadOrders();
      },
      error: (err) => {
        this.savingOrderId = null;
        this.error = err.error?.error ||
          'Unable to save this courier assignment.';
        this.cdr.markForCheck();
      }
    });
  }
}