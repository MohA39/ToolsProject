import { Component, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterLink } from '@angular/router';

import {
  CourierDemoService,
  CourierOrder,
  AssignmentStatus
} from '../../../services/courier-demo.service';

type OrderFilter = 'All' | AssignmentStatus;

@Component({
  selector: 'app-assigned-orders',
  standalone: true,
  imports: [CommonModule, RouterLink],
  templateUrl: './assigned-orders.component.html',
  styleUrl: './assigned-orders.component.css'
})
export class AssignedOrdersComponent {

  private readonly courierService = inject(CourierDemoService);

  orders: CourierOrder[] = this.courierService.getAssignedOrders();

  activeFilter: OrderFilter = 'All';

  readonly filters: OrderFilter[] = [
    'All',
    'Awaiting response',
    'Accepted',
    'Declined'
  ];

  message = '';

  get visibleOrders(): CourierOrder[] {
    if (this.activeFilter === 'All') {
      return this.orders;
    }

    return this.orders.filter(
      order => order.assignmentStatus === this.activeFilter
    );
  }

  get totalOrders(): number {
    return this.orders.length;
  }

  get pendingCount(): number {
    return this.orders.filter(
      order => order.assignmentStatus === 'Awaiting response'
    ).length;
  }

  get acceptedCount(): number {
    return this.orders.filter(
      order => order.assignmentStatus === 'Accepted'
    ).length;
  }

  get declinedCount(): number {
    return this.orders.filter(
      order => order.assignmentStatus === 'Declined'
    ).length;
  }

  setFilter(filter: OrderFilter): void {
    this.activeFilter = filter;
    this.message = '';
  }

  acceptOrder(order: CourierOrder): void {
    if (order.assignmentStatus !== 'Awaiting response') {
      return;
    }

    this.orders = this.courierService.respondToOrder(
      order.id,
      'Accepted'
    );

    this.message = `Order #${order.id} accepted successfully!`;
  }

  declineOrder(order: CourierOrder): void {
    if (order.assignmentStatus !== 'Awaiting response') {
      return;
    }

    const confirmed = window.confirm(
      `Are you sure you want to decline order #${order.id}?`
    );

    if (!confirmed) return;

    this.orders = this.courierService.respondToOrder(
      order.id,
      'Declined'
    );

    this.message = `Order #${order.id} declined.`;
  }

  resetOrders(): void {
    this.orders = this.courierService.resetDemo();
    this.activeFilter = 'All';
    this.message = 'Demo orders have been reset.';
  }
}