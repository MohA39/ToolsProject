
import { Component, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ActivatedRoute, RouterLink } from '@angular/router';

import {
  CourierDemoService,
  CourierOrder
} from '../../../services/courier-demo.service';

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
  private readonly courierService = inject(CourierDemoService);

  order: CourierOrder | null = null;
  message = '';
  error = '';

  readonly steps = [
    'Pending',
    'Picked Up',
    'In Transit',
    'Delivered'
  ];

  ngOnInit(): void {

    // Read the order ID from the URL
    this.route.paramMap.subscribe(params => {

      const id = Number(params.get('id'));

      this.message = '';
      this.error = '';

      if (!Number.isInteger(id) || id <= 0) {
        this.order = null;
        this.error = 'Invalid order number.';
        return;
      }

      this.loadOrder(id);
    });
  }

  loadOrder(id: number): void {

    const orders = this.courierService.getAssignedOrders();

    this.order = orders.find(order => order.id === id) ?? null;

    if (!this.order) {
      this.error = 'Order not found in the demo assignments.';
    }
  }

  // Current position in the delivery timeline
  get currentStepIndex(): number {

    if (!this.order) return -1;

    return this.steps.indexOf(this.order.status);
  }

  // Calculate the next allowed status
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

  get canUpdate(): boolean {

    return this.order?.assignmentStatus === 'Accepted'
      && this.nextStatus !== null;
  }

  get isDelivered(): boolean {
    return this.order?.status === 'Delivered';
  }

  // Advance the package to its next delivery stage
  updateStatus(): void {

    if (!this.order || !this.canUpdate) return;

    const next = this.nextStatus;

    if (!next) return;

    const updated = this.courierService.updateDeliveryStatus(
      this.order.id,
      next
    );

    if (!updated) {
      this.message = 'This status change is not allowed.';
      return;
    }

    this.order = updated;

    this.message =
      `Package #${updated.id} updated to ${updated.status}!`;
  }
}