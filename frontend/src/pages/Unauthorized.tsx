import { ShieldAlert } from 'lucide-react';
import { Link, useNavigate } from 'react-router-dom';
import { Button, buttonVariants } from '@/components/ui/button';
import { useAppDispatch, useSession } from '@/hooks/useSession';
import { roleLabel } from '@/lib/permissions';
import { homePath } from '@/lib/session';
import { logout } from '@/store/slices/authSlice';
import { StatusPage } from './system/StatusPage';

/** 403: signed in, but the active role may not open this page. */
export default function Unauthorized() {
  const { user, membership } = useSession();
  const dispatch = useAppDispatch();
  const navigate = useNavigate();
  const home = user ? homePath(user) : '/login';

  return (
    <div className="min-h-screen bg-background text-foreground">
      <StatusPage
        code="403"
        title="You don't have access to this page"
        description={
          user ? (
            <>
              You are signed in as <span className="font-medium text-foreground">{user.email}</span>
              {membership ? <> with the {roleLabel(membership.role)} role</> : null}. Ask an owner of the account for access,
              or switch to another workspace.
            </>
          ) : (
            'Sign in to continue.'
          )
        }
        icon={ShieldAlert}
        actions={
          <>
            {home !== '/unauthorized' && (
              <Link to={home} className={buttonVariants()}>
                Back to dashboard
              </Link>
            )}
            {user && (
              <Button
                variant="outline"
                onClick={() => {
                  dispatch(logout('signed_out'));
                  navigate('/login');
                }}
              >
                Sign in with another account
              </Button>
            )}
          </>
        }
      />
    </div>
  );
}
