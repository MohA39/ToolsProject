import { Component, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';

import {
  CourierDemoService,
  CourierOrder
} from '../../../services/courier-demo.service';

type AssignmentFilter =
  | 'All'
  | 'Assigned'
  | 'Unassigned'
  | 'Completed';

@Component({
  selector: 'app-courier-assignments',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './courier-assignments.component.html',
  styleUrl: './courier-assignments.component.css'
})
export class CourierAssignmentsComponent {

  private readonly courierService = inject(CourierDemoService);

  orders: CourierOrder[] = [];
  couriers = this.courierService.getAvailableCouriers();

  selectedCourier: Record<number, string> = {};

  searchTerm = '';
  activeFilter: AssignmentFilter = 'All';

  message = '';
  error = '';

  readonly filters: AssignmentFilter[] = [
    'All',
    'Assigned',
    'Unassigned',
    'Completed'
  ];

  constructor() {
    this.loadOrders();
  }

  loadOrders(): void {
    this.orders = this.courierService.getAllOrders();

    this.selectedCourier = {};

    for (const order of this.orders) {
      this.selectedCourier[order.id] = order.courierId ?? '';
    }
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

  get filteredOrders(): CourierOrder[] {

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

        const courierName = this.courierService
          .getCourierName(order.courierId);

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

  getCourierName(id: string | null): string {
    return this.courierService.getCourierName(id);
  }

  setFilter(filter: AssignmentFilter): void {
    this.activeFilter = filter;
  }

  // Prevent reassigning finished orders
  isLocked(order: CourierOrder): boolean {
    return (
      order.status === 'Delivered' ||
      order.status === 'Cancelled'
    );
  }

  canSave(order: CourierOrder): boolean {

    const newCourierId = this.selectedCourier[order.id];

    return (
      !this.isLocked(order) &&
      !!newCourierId &&
      newCourierId !== order.courierId
    );
  }

  // Save the new courier assignment
  saveAssignment(order: CourierOrder): void {

    if (!this.canSave(order)) return;

    const newCourierId = this.selectedCourier[order.id];

    const newCourierName = this.getCourierName(newCourierId);

    const confirmed = window.confirm(
      `Assign order #${order.id} to ${newCourierName}?`
    );

    if (!confirmed) return;

    const updated = this.courierService.assignCourier(
      order.id,
      newCourierId
    );

    if (!updated) {
      this.error = 'Unable to update this assignment.';
      this.message = '';
      return;
    }

    this.loadOrders();

    this.error = '';
    this.message =
      `Order #${order.id} assigned to ${newCourierName} successfully!`;
  }

  resetDemo(): void {

    const confirmed = window.confirm(
      'Reset all demo orders and courier assignments?'
    );

    if (!confirmed) return;

    this.courierService.resetDemo();

    this.loadOrders();

    this.message = 'Demo assignments have been reset.';
    this.error = '';
    this.searchTerm = '';
    this.activeFilter = 'All';
  }
}