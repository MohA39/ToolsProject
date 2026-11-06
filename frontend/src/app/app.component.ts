import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';
import { Router, RouterLink, RouterOutlet } from '@angular/router';
import { AuthService } from './services/auth.service';

@Component({
  selector: 'app-root',
  standalone: true,
  imports: [CommonModule, RouterOutlet, RouterLink],
  template: `
    <nav *ngIf="auth.isLoggedIn()" class="nav">
      <img src="assets/star.png" alt="" height="32">

      <ng-container *ngIf="auth.role() === 'user'">
        <a routerLink="/create-order">New order</a>
        <a routerLink="/my-orders">My orders</a>
      </ng-container>

      <a *ngIf="auth.role() === 'admin'" routerLink="/admin/orders">
        Manage orders
      </a>

      <button type="button" class="btn small" (click)="logout()">Log out</button>
    </nav>

    <router-outlet></router-outlet>
  `,
  styles: [`
    .nav {
      display: flex;
      align-items: center;
      gap: 16px;
      padding: 10px 20px;
      background: #fff;
      box-shadow: 0 1px 6px rgba(43, 58, 120, .1);
    }
    .nav button { margin-left: auto; }
  `]
})
export class AppComponent {
  constructor(public auth: AuthService, private router: Router) {}

  logout(): void {
    this.auth.logout();
    this.router.navigate(['/login']);
  }
}
