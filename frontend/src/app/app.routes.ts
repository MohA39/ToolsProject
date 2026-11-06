import { CourierAssignmentsComponent } from './pages/admin/courier-assignments/courier-assignments.component';
import { UpdateStatusComponent } from './pages/courier/update-status/update-status.component';
import { AssignedOrdersComponent } from './pages/courier/assigned-orders/assigned-orders.component';
import { OrderDetailsComponent } from './pages/order-details/order-details.component';
import { Routes } from '@angular/router';
import { inject } from '@angular/core';
import { Router, CanActivateFn } from '@angular/router';
import { AuthService } from './services/auth.service';
import { RegisterComponent } from './pages/register/register.component';
import { LoginComponent } from './pages/login/login.component';
import { CreateOrderComponent } from './pages/create-order/create-order.component';
import { MyOrdersComponent } from './pages/my-orders/my-orders.component';
import { ManageOrdersComponent } from './pages/manage-orders/manage-orders.component';

const authGuard: CanActivateFn = (route) => {
  const auth = inject(AuthService);
  const router = inject(Router);
  const requiredRole = route.data['role'] as string | undefined;

  if (!auth.isLoggedIn()) return router.createUrlTree(['/login']);
  if (requiredRole && auth.role() !== requiredRole) {
    return router.createUrlTree(['/login']);
  }

  return true;
};

export const routes: Routes = [
  { path: '', redirectTo: 'login', pathMatch: 'full' },
  { path: 'register', component: RegisterComponent },
  { path: 'login', component: LoginComponent },
  {
    path: 'create-order',
    component: CreateOrderComponent,
    canActivate: [authGuard],
    data: { role: 'user' }
  },
  {
    path: 'my-orders',
    component: MyOrdersComponent,
    canActivate: [authGuard],
    data: { role: 'user' }
  },
  {
    path: 'admin/orders',
    component: ManageOrdersComponent,
    canActivate: [authGuard],
    data: { role: 'admin' }
  },
  {
  path: 'preview/order-details/:id',
  component: OrderDetailsComponent,
  data: { demo: true }
  },
  {
  path: 'orders/:id',
  component: OrderDetailsComponent,
  canActivate: [authGuard],
  data: { role: 'user' }
  },
  {
  path: 'preview/courier/assigned-orders',
  component: AssignedOrdersComponent
  },
  {
  path: 'preview/courier/update-status/:id',
  component: UpdateStatusComponent
  },
  {
  path: 'preview/admin/courier-assignments',
  component: CourierAssignmentsComponent
  },
  {
  path: 'admin/courier-assignments',
  component: CourierAssignmentsComponent,
  canActivate: [authGuard],
  data: { role: 'admin' }
  },
  { path: '**', redirectTo: 'login' }
];
