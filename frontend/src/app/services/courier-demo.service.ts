import { Injectable } from '@angular/core';
import { Order } from './order.service';

export type AssignmentStatus =
  | 'Awaiting response'
  | 'Accepted'
  | 'Declined';

export interface Courier {
  id: string;
  name: string;
  available: boolean;
}

export interface CourierOrder extends Order {
  assignmentStatus: AssignmentStatus;
  courierId: string | null;
}

// The courier we simulate in Feature #7 and #8
export const DEMO_COURIER_ID = 'C001';

const DEMO_COURIERS: Courier[] = [
  { id: 'C001', name: 'Mariam Hassan', available: true },
  { id: 'C002', name: 'Omar Khaled', available: true },
  { id: 'C003', name: 'Salma Adel', available: true },
  { id: 'C004', name: 'Ahmed Samir', available: false }
];

const DEMO_ORDERS: CourierOrder[] = [
  {
    id: 1001,
    pickupLocation: 'New Cairo, Cairo',
    dropoffLocation: 'Maadi, Cairo',
    packageDetails: 'Handmade accessories',
    deliveryTime: '2026-11-10T14:30:00',
    status: 'Pending',
    assignmentStatus: 'Awaiting response',
    courierId: 'C001'
  },
  {
    id: 1002,
    pickupLocation: 'Nasr City, Cairo',
    dropoffLocation: 'Sheikh Zayed, Giza',
    packageDetails: 'Clothing order - 2 items',
    deliveryTime: '2026-11-09T12:00:00',
    status: 'In Transit',
    assignmentStatus: 'Accepted',
    courierId: 'C001'
  },
  {
    id: 1003,
    pickupLocation: 'Heliopolis, Cairo',
    dropoffLocation: 'Dokki, Giza',
    packageDetails: 'Books and stationery',
    deliveryTime: '2026-11-05T16:00:00',
    status: 'Delivered',
    assignmentStatus: 'Accepted',
    courierId: 'C001'
  },
  {
    id: 1004,
    pickupLocation: 'October City, Giza',
    dropoffLocation: 'Mohandessin, Giza',
    packageDetails: 'Small electronics package',
    deliveryTime: '2026-11-11T10:00:00',
    status: 'Pending',
    assignmentStatus: 'Awaiting response',
    courierId: 'C001'
  },
  {
    id: 1005,
    pickupLocation: 'Zamalek, Cairo',
    dropoffLocation: 'New Cairo, Cairo',
    packageDetails: 'Gift box',
    deliveryTime: '2026-11-12T11:00:00',
    status: 'Pending',
    assignmentStatus: 'Awaiting response',
    courierId: 'C002'
  },
  {
    id: 1006,
    pickupLocation: 'Dokki, Giza',
    dropoffLocation: 'Heliopolis, Cairo',
    packageDetails: 'Office supplies',
    deliveryTime: '2026-11-13T15:00:00',
    status: 'Picked Up',
    assignmentStatus: 'Accepted',
    courierId: 'C003'
  },
  {
    id: 1007,
    pickupLocation: 'Maadi, Cairo',
    dropoffLocation: 'Nasr City, Cairo',
    packageDetails: 'Small parcel',
    deliveryTime: '2026-11-14T09:00:00',
    status: 'Pending',
    assignmentStatus: 'Awaiting response',
    courierId: null
  }
];

@Injectable({
  providedIn: 'root'
})
export class CourierDemoService {

  private readonly storageKey = 'courier-demo-orders-v1';

  getCouriers(): Courier[] {
    return DEMO_COURIERS.map(courier => ({ ...courier }));
  }

  getAvailableCouriers(): Courier[] {
    return this.getCouriers().filter(c => c.available);
  }

  getCourierName(id: string | null): string {
    if (!id) return 'Not assigned';

    return this.getCouriers().find(c => c.id === id)?.name
      ?? 'Unknown courier';
  }

  // Used by the admin: all orders and assignments
  getAllOrders(): CourierOrder[] {
    try {
      const saved = localStorage.getItem(this.storageKey);

      if (saved) {
        const stored = JSON.parse(saved);

        if (Array.isArray(stored)) {

          // Merge previously saved demo orders with new data.
          // This keeps your Feature #7 and #8 progress.
          return DEMO_ORDERS.map(fresh => {

            const previous = stored.find(
              (item: Partial<CourierOrder>) =>
                item.id === fresh.id
            );

            if (!previous) {
              return { ...fresh };
            }

            const validCourierId =
              previous.courierId === null ||
              typeof previous.courierId === 'string';

            return {
              ...fresh,
              ...previous,
              courierId: validCourierId
                ? previous.courierId
                : fresh.courierId
            } as CourierOrder;
          });
        }
      }
    } catch {
      // Use initial data if browser storage is invalid.
    }

    return DEMO_ORDERS.map(order => ({ ...order }));
  }

  // Used by Feature #7 and #8:
  // only packages belonging to the demo courier
  getAssignedOrders(): CourierOrder[] {
    return this.getAllOrders().filter(
      order => order.courierId === DEMO_COURIER_ID
    );
  }

  private saveOrders(orders: CourierOrder[]): void {
    localStorage.setItem(
      this.storageKey,
      JSON.stringify(orders)
    );
  }

  // Feature #7: Accept or decline assignment
  respondToOrder(
    id: number,
    decision: 'Accepted' | 'Declined'
  ): CourierOrder[] {

    const orders = this.getAllOrders();

    const order = orders.find(item => item.id === id);

    if (
      order &&
      order.courierId === DEMO_COURIER_ID &&
      order.assignmentStatus === 'Awaiting response'
    ) {
      order.assignmentStatus = decision;
      this.saveOrders(orders);
    }

    return this.getAssignedOrders();
  }

  // Feature #8: Update delivery progress
  updateDeliveryStatus(
    id: number,
    nextStatus: 'Picked Up' | 'In Transit' | 'Delivered'
  ): CourierOrder | null {

    const orders = this.getAllOrders();

    const order = orders.find(item => item.id === id);

    if (
      !order ||
      order.courierId !== DEMO_COURIER_ID ||
      order.assignmentStatus !== 'Accepted'
    ) {
      return null;
    }

    const stages = [
      'Pending',
      'Picked Up',
      'In Transit',
      'Delivered'
    ];

    const currentIndex = stages.indexOf(order.status);

    if (
      currentIndex < 0 ||
      stages[currentIndex + 1] !== nextStatus
    ) {
      return null;
    }

    order.status = nextStatus;

    this.saveOrders(orders);

    return { ...order };
  }

  // Feature #10: Assign or reassign a courier
  assignCourier(
    orderId: number,
    courierId: string
  ): CourierOrder | null {

    const orders = this.getAllOrders();

    const order = orders.find(item => item.id === orderId);

    const courier = this.getAvailableCouriers().find(
      item => item.id === courierId
    );

    if (!order || !courier) return null;

    // Completed/cancelled orders cannot be reassigned.
    if (
      order.status === 'Delivered' ||
      order.status === 'Cancelled' ||
      order.courierId === courierId
    ) {
      return null;
    }

    order.courierId = courierId;

    // The newly assigned courier must accept the job.
    order.assignmentStatus = 'Awaiting response';

    this.saveOrders(orders);

    return { ...order };
  }

  // Reset shared data for testing
  resetDemo(): CourierOrder[] {
    localStorage.removeItem(this.storageKey);
    return this.getAssignedOrders();
  }
}