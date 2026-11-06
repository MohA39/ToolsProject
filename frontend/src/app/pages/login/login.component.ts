import { ChangeDetectorRef, Component, inject } from '@angular/core';
import { finalize } from 'rxjs';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { AuthService, LoginData } from '../../services/auth.service';

@Component({
  selector: 'app-login',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterLink],
  template: `
    <div class="page center">
      <img src="assets/hello.png" alt="Hello" height="110">
     

      <form #formElement="ngForm" (ngSubmit)="submit()">
        <div class="field">
          <label for="email">Email</label>
          <input id="email" name="email" type="email"
                 [(ngModel)]="form.email" required email autocomplete="email">
        </div>

        <div class="field">
          <label for="password">Password</label>
          <input id="password" name="password" type="password"
                 [(ngModel)]="form.password" required autocomplete="current-password">
        </div>

        <p class="error" *ngIf="error">{{ error }}</p>
        <button class="btn" type="submit"
                [disabled]="formElement.invalid || loading">
          {{ loading ? 'Logging in...' : 'Log in' }}
        </button>
      </form>

      <p>I don't have an account <a routerLink="/register"><b>Sign up</b></a></p>
    </div>
  `
})
export class LoginComponent {
  private readonly changeDetector = inject(ChangeDetectorRef);
  form: LoginData = { email: '', password: '' };
  error = '';
  loading = false;

  constructor(private auth: AuthService, private router: Router) {}

  submit(): void {
    if (this.loading) return;

    this.loading = true;
    this.error = '';

    this.auth.login(this.form).pipe(
      finalize(() => this.changeDetector.markForCheck())
    ).subscribe({
      next: response => {
        if (response.user.role === 'admin') {
          this.router.navigate(['/admin/orders']);
        } else if (response.user.role === 'courier') {
          // Courier pages are handled by the other frontend teammate.
          this.router.navigate(['/login']);
        } else {
          this.router.navigate(['/my-orders']);
        }
      },
      error: err => {
        this.error = err.error?.error || err.error?.message || 'Wrong email or password.';
        this.loading = false;
      }
    });
  }
}
